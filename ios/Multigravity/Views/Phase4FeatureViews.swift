import SwiftUI
import UIKit

private func isRequestCancellation(_ error: Error) -> Bool {
    if error is CancellationError || Task.isCancelled {
        return true
    }
    if let urlErr = error as? URLError, urlErr.code == .cancelled {
        return true
    }
    let nsErr = error as NSError
    return nsErr.domain == NSURLErrorDomain && nsErr.code == NSURLErrorCancelled
}

// MARK: - 1. BrowserViewerSheet (Remote Live Browser Frame & Touch Takeover)

public struct BrowserViewerSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii
    public let cascadeId: String?
    public let initialNavigateURL: String?

    @State private var tabs: [BrowserViewerTab] = []
    @State private var selectedTabId: String? = nil
    @State private var sessionId: String? = nil
    @State private var controlToken: String? = nil
    @State private var isControlling: Bool = false
    @State private var frameImage: UIImage? = nil
    @State private var frameWidthPx: Int = 1280
    @State private var frameHeightPx: Int = 800
    @State private var addressText: String = ""
    @State private var inputTextToSend: String = ""
    @State private var isInputMasked: Bool = false
    @State private var isLoading: Bool = true
    @State private var isBusyAction: Bool = false
    @State private var errorMessage: String? = nil
    @State private var statusBanner: String? = nil
    @State private var pollTask: Task<Void, Never>? = nil
    @State private var lastRenewAt: Date = .distantPast
    @State private var didInitialNavigate: Bool = false

    public init(cascadeId: String? = nil, initialNavigateURL: String? = nil) {
        self.cascadeId = cascadeId
        self.initialNavigateURL = initialNavigateURL
    }

    private var gatewayURL: URL? { AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL }

    public var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                centeredTitle: String(localized: "浏览器实时接管"),
                showBottomDivider: true
            ) {
                Button(String(localized: "关闭")) { dismiss() }
                    .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkPrimary)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 6)
                    .background(OnyxTheme.surface, in: radii.fieldShape)
                    .overlay(radii.fieldShape.stroke(OnyxTheme.outlineBorder, lineWidth: 0.8))
                    .buttonStyle(.plain)
            } trailing: {
                Button {
                    Task {
                        if isControlling {
                            await releaseControl()
                        } else {
                            await acquireControl()
                        }
                    }
                } label: {
                    Text(isControlling ? String(localized: "释放") : String(localized: "接管"))
                        .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                        .foregroundColor(isControlling ? OnyxTheme.warning : OnyxTheme.actionFg)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 6)
                        .background(isControlling ? OnyxTheme.warning.opacity(0.12) : OnyxTheme.actionBg, in: radii.fieldShape)
                        .overlay(
                            radii.fieldShape.stroke(isControlling ? OnyxTheme.warning.opacity(0.4) : Color.clear, lineWidth: 0.8)
                        )
                }
                .buttonStyle(.plain)
                .disabled(isBusyAction || sessionId == nil)
            }

            // Address & Navigation Bar
            HStack(spacing: 6) {
                Button { sendNavAction("back") } label: {
                    Image(systemName: "chevron.left").font(.system(size: 13, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .frame(width: 28, height: 28)
                }
                .buttonStyle(.plain)
                .disabled(!isControlling || isBusyAction)
                .opacity((!isControlling || isBusyAction) ? 0.35 : 1)
                .accessibilityLabel(String(localized: "后退"))

                Button { sendNavAction("forward") } label: {
                    Image(systemName: "chevron.right").font(.system(size: 13, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .frame(width: 28, height: 28)
                }
                .buttonStyle(.plain)
                .disabled(!isControlling || isBusyAction)
                .opacity((!isControlling || isBusyAction) ? 0.35 : 1)
                .accessibilityLabel(String(localized: "前进"))

                Button { sendNavAction("reload") } label: {
                    Image(systemName: "arrow.clockwise").font(.system(size: 12, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .frame(width: 28, height: 28)
                }
                .buttonStyle(.plain)
                .disabled(isBusyAction)
                .accessibilityLabel(String(localized: "刷新页面"))

                TextField("https://...", text: $addressText)
                    .font(OnyxFont.mono(OnyxFont.sm))
                    .foregroundColor(OnyxTheme.inkPrimary)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .keyboardType(.URL)
                    .submitLabel(.go)
                    .padding(.horizontal, 9)
                    .padding(.vertical, 7)
                    .background(OnyxTheme.surface)
                    .clipShape(RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                            .stroke(OnyxTheme.border, lineWidth: 0.7)
                    )
                    .onSubmit {
                        let target = addressText.trimmingCharacters(in: .whitespacesAndNewlines)
                        if !target.isEmpty { navigateTo(target) }
                    }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(OnyxTheme.shell)

            // Tab Switcher (only if multiple tabs exist)
            if tabs.count > 1 {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(tabs) { tab in
                            let active = tab.tabId == selectedTabId
                            Button {
                                Task { await switchToTab(tab.tabId) }
                            } label: {
                                Text(tab.displayTitle)
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: active ? .semibold : .regular))
                                    .lineLimit(1)
                                    .frame(maxWidth: 140)
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 5)
                                    .background(active ? OnyxTheme.actionBg : OnyxTheme.surface)
                                    .foregroundColor(active ? OnyxTheme.actionFg : OnyxTheme.inkPrimary)
                                    .clipShape(radii.fieldShape)
                                    .overlay(
                                        radii.fieldShape.stroke(active ? Color.clear : OnyxTheme.border, lineWidth: 0.7)
                                    )
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.horizontal, 12)
                    .padding(.bottom, 8)
                }
                .background(OnyxTheme.shell)
            }

            OnyxHairlineDivider()

            // Live Frame Canvas
            ZStack {
                OnyxTheme.shell
                if let img = frameImage {
                    GeometryReader { geo in
                        let aspect = CGFloat(max(frameWidthPx, 1)) / CGFloat(max(frameHeightPx, 1))
                        let fitSize = fittedSize(container: geo.size, aspect: aspect)
                        let originX = (geo.size.width - fitSize.width) / 2
                        let originY = (geo.size.height - fitSize.height) / 2

                        Image(uiImage: img)
                            .resizable()
                            .aspectRatio(contentMode: .fit)
                            .frame(width: fitSize.width, height: fitSize.height)
                            .position(x: geo.size.width / 2, y: geo.size.height / 2)
                            .contentShape(Rectangle())
                            .gesture(
                                SpatialTapGesture()
                                    .onEnded { value in
                                        guard isControlling else {
                                            statusBanner = String(localized: "请先点击右上角「接管」获取控制权")
                                            return
                                        }
                                        let relX = (value.location.x - originX) / max(fitSize.width, 1)
                                        let relY = (value.location.y - originY) / max(fitSize.height, 1)
                                        guard relX >= 0, relX <= 1, relY >= 0, relY <= 1 else { return }
                                        let px = Int((relX * CGFloat(frameWidthPx)).rounded())
                                        let py = Int((relY * CGFloat(frameHeightPx)).rounded())
                                        sendTap(x: px, y: py)
                                    }
                            )
                    }
                } else if isLoading {
                    VStack(spacing: 10) {
                        ProgressView()
                        Text("正在连接宿主机浏览器画面...")
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(OnyxTheme.inkMuted)
                    }
                } else if let err = errorMessage {
                    VStack(spacing: 10) {
                        Image(systemName: "safari")
                            .font(.system(size: 30))
                            .foregroundColor(OnyxTheme.warning)
                        Text(err)
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .multilineTextAlignment(.center)
                            .padding(.horizontal, 24)
                        Button("重试连接") {
                            Task { await bootstrapViewer() }
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 8, horizontalPadding: 16))
                    }
                } else {
                    Text("暂无可用浏览器标签页")
                        .font(OnyxFont.sans(OnyxFont.base))
                        .foregroundColor(OnyxTheme.inkMuted)
                }

                if let banner = statusBanner {
                    VStack {
                        Spacer()
                        Text(banner)
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                            .foregroundColor(OnyxTheme.actionFg)
                            .padding(.horizontal, 12)
                            .padding(.vertical, 6)
                            .background(OnyxTheme.actionBg.opacity(0.92))
                            .clipShape(radii.fieldShape)
                            .padding(.bottom, 10)
                    }
                    .allowsHitTesting(false)
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)

            // Interactive Control Bar (Scroll + Paste/Type + Enter)
            if isControlling {
                OnyxHairlineDivider()
                VStack(spacing: 8) {
                    HStack(spacing: 8) {
                        HStack(spacing: 6) {
                            Group {
                                if isInputMasked {
                                    SecureField("输入文本 / 密码 / 验证码并发送...", text: $inputTextToSend)
                                } else {
                                    TextField("输入文本 / 密码 / 验证码并发送...", text: $inputTextToSend)
                                }
                            }
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .submitLabel(.send)
                            .onSubmit { sendTypedText() }

                            Button {
                                isInputMasked.toggle()
                            } label: {
                                Image(systemName: isInputMasked ? "eye.slash" : "eye")
                                    .font(.system(size: 13, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                    .frame(width: 24, height: 24)
                                    .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            .accessibilityLabel(isInputMasked ? String(localized: "显示明文") : String(localized: "隐藏密码"))
                        }
                        .padding(.horizontal, 10)
                        .padding(.vertical, 7)
                        .background(OnyxTheme.frame)
                        .clipShape(RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                .stroke(OnyxTheme.border, lineWidth: 0.7)
                        )

                        Button("输入") { sendTypedText() }
                            .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: false, verticalPadding: 7, horizontalPadding: 14))
                            .disabled(inputTextToSend.isEmpty || isBusyAction)
                    }
                    HStack(spacing: 6) {
                        Button { sendWheel(deltaY: -360) } label: {
                            Label("上滑", systemImage: "arrow.up")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 5, horizontalPadding: 9))

                        Button { sendWheel(deltaY: 360) } label: {
                            Label("下滑", systemImage: "arrow.down")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 5, horizontalPadding: 9))

                        Button { sendKey(key: "Enter", code: "Enter", keyCode: 13) } label: {
                            Text("回车")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 5, horizontalPadding: 9))

                        Button { sendKey(key: "Backspace", code: "Backspace", keyCode: 8) } label: {
                            Image(systemName: "delete.left")
                                .font(.system(size: 12))
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 5, horizontalPadding: 9))
                        .accessibilityLabel(String(localized: "退格"))

                        Spacer()

                        Button { Task { await fetchFrameOnce() } } label: {
                            Label("刷新", systemImage: "camera.viewfinder")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 5, horizontalPadding: 9))
                    }
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 9)
                .background(OnyxTheme.surface)
            }
        }
        .onyxSheetSurface()
        .task {
            await bootstrapViewer()
        }
        .onDisappear {
            pollTask?.cancel()
            pollTask = nil
            let sid = sessionId
            let tok = controlToken
            let cid = cascadeId
            let tid = selectedTabId
            if let gw = gatewayURL {
                Task.detached {
                    if let tok, !tok.isEmpty {
                        try? await APIClient.shared.releaseBrowserControl(cascadeId: cid, sessionId: sid, tabId: tid, controlToken: tok, baseURL: gw)
                    }
                    if let sid, !sid.isEmpty {
                        try? await APIClient.shared.closeBrowserView(sessionId: sid, baseURL: gw)
                    }
                }
            }
        }
    }

    private func fittedSize(container: CGSize, aspect: CGFloat) -> CGSize {
        guard container.width > 0, container.height > 0, aspect > 0 else { return container }
        let containerAspect = container.width / container.height
        if aspect > containerAspect {
            return CGSize(width: container.width, height: container.width / aspect)
        } else {
            return CGSize(width: container.height * aspect, height: container.height)
        }
    }

    @MainActor
    private func bootstrapViewer() async {
        guard let gw = gatewayURL else {
            errorMessage = String(localized: "未连接到网关")
            isLoading = false
            return
        }
        isLoading = true
        errorMessage = nil
        do {
            let tabsResp = try await APIClient.shared.fetchBrowserTabs(cascadeId: cascadeId, baseURL: gw)
            let list = tabsResp.tabs ?? []
            tabs = list
            let chosen = list.first(where: { $0.active == true }) ?? list.first
            selectedTabId = chosen?.tabId
            if let u = chosen?.url { addressText = u }
            if let w = chosen?.widthPx, w > 0 { frameWidthPx = w }
            if let h = chosen?.heightPx, h > 0 { frameHeightPx = h }

            let openResp = try await APIClient.shared.openBrowserView(cascadeId: cascadeId, tabId: selectedTabId, baseURL: gw)
            sessionId = openResp.sessionId
            if let tid = openResp.tab?.tabId, !tid.isEmpty { selectedTabId = tid }
            if let u = openResp.tab?.url, !u.isEmpty { addressText = u }
            lastRenewAt = Date()

            // If launched from OAuth hybrid flow with a target URL, take control and navigate automatically.
            if let initURL = initialNavigateURL, !initURL.isEmpty, !didInitialNavigate {
                didInitialNavigate = true
                await acquireControl()
                navigateTo(initURL)
            } else {
                await fetchFrameOnce()
            }
            isLoading = false
            startPolling()
        } catch {
            if isRequestCancellation(error) {
                isLoading = false
                return
            }
            errorMessage = error.localizedDescription
            isLoading = false
        }
    }

    @MainActor
    private func switchToTab(_ tabId: String) async {
        selectedTabId = tabId
        await fetchFrameOnce()
    }

    @MainActor
    private func startPolling() {
        pollTask?.cancel()
        pollTask = Task {
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 750_000_000)
                if Task.isCancelled { break }
                if let sid = sessionId, let gw = gatewayURL, Date().timeIntervalSince(lastRenewAt) > 25 {
                    try? await APIClient.shared.renewBrowserView(sessionId: sid, baseURL: gw)
                    lastRenewAt = Date()
                }
                await fetchFrameOnce()
            }
        }
    }

    @MainActor
    private func fetchFrameOnce() async {
        guard let gw = gatewayURL else { return }
        do {
            let resp = try await APIClient.shared.readBrowserFrame(
                cascadeId: cascadeId,
                sessionId: sessionId,
                tabId: selectedTabId,
                maxWidthPx: 960,
                maxHeightPx: 1440,
                baseURL: gw
            )
            if let w = resp.tab?.widthPx ?? resp.widthPx, w > 0 { frameWidthPx = w }
            if let h = resp.tab?.heightPx ?? resp.heightPx, h > 0 { frameHeightPx = h }
            if let u = resp.tab?.url, !u.isEmpty { addressText = u }
            if let b64 = resp.imageData, !b64.isEmpty,
               let data = Data(base64Encoded: b64),
               let img = UIImage(data: data) {
                frameImage = img
                errorMessage = nil
            }
        } catch {
            if isRequestCancellation(error) { return }
            if frameImage == nil {
                errorMessage = error.localizedDescription
            }
        }
    }

    @MainActor
    private func acquireControl() async {
        guard let gw = gatewayURL else { return }
        isBusyAction = true
        defer { isBusyAction = false }
        do {
            let resp = try await APIClient.shared.takeBrowserControl(
                cascadeId: cascadeId,
                sessionId: sessionId,
                tabId: selectedTabId,
                baseURL: gw
            )
            controlToken = resp.controlToken
            isControlling = true
            flashStatus(String(localized: "已接管控制权，轻触画面即可点击"))
        } catch {
            flashStatus(error.localizedDescription)
        }
    }

    @MainActor
    private func releaseControl() async {
        guard let gw = gatewayURL else { return }
        isBusyAction = true
        defer { isBusyAction = false }
        try? await APIClient.shared.releaseBrowserControl(
            cascadeId: cascadeId,
            sessionId: sessionId,
            tabId: selectedTabId,
            controlToken: controlToken,
            baseURL: gw
        )
        controlToken = nil
        isControlling = false
        flashStatus(String(localized: "已交还浏览器控制权"))
    }

    private func sendNavAction(_ action: String) {
        guard let gw = gatewayURL else { return }
        isBusyAction = true
        Task { @MainActor in
            defer { isBusyAction = false }
            do {
                _ = try await APIClient.shared.controlBrowserTab(
                    cascadeId: cascadeId,
                    sessionId: sessionId,
                    tabId: selectedTabId,
                    controlToken: controlToken,
                    action: action,
                    baseURL: gw
                )
                try? await Task.sleep(nanoseconds: 250_000_000)
                await fetchFrameOnce()
            } catch {
                flashStatus(error.localizedDescription)
            }
        }
    }

    private func navigateTo(_ rawURL: String) {
        guard let gw = gatewayURL else { return }
        let target = rawURL.contains("://") ? rawURL : "https://\(rawURL)"
        addressText = target
        isBusyAction = true
        Task { @MainActor in
            defer { isBusyAction = false }
            do {
                _ = try await APIClient.shared.controlBrowserTab(
                    cascadeId: cascadeId,
                    sessionId: sessionId,
                    tabId: selectedTabId,
                    controlToken: controlToken,
                    action: "navigate",
                    url: target,
                    baseURL: gw
                )
                try? await Task.sleep(nanoseconds: 350_000_000)
                await fetchFrameOnce()
            } catch {
                flashStatus(error.localizedDescription)
            }
        }
    }

    private func sendTap(x: Int, y: Int) {
        guard let gw = gatewayURL else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        let events: [[String: JSONValue]] = [
            ["kind": .string("pointer_down"), "x": .int(x), "y": .int(y), "buttons": .int(1), "clickCount": .int(1)],
            ["kind": .string("pointer_up"), "x": .int(x), "y": .int(y), "buttons": .int(0), "clickCount": .int(1)]
        ]
        Task { @MainActor in
            do {
                _ = try await APIClient.shared.controlBrowserTab(
                    cascadeId: cascadeId,
                    sessionId: sessionId,
                    tabId: selectedTabId,
                    controlToken: controlToken,
                    action: "input_event",
                    inputEvents: events,
                    baseURL: gw
                )
                try? await Task.sleep(nanoseconds: 200_000_000)
                await fetchFrameOnce()
            } catch {
                flashStatus(error.localizedDescription)
            }
        }
    }

    private func sendWheel(deltaY: Int) {
        guard let gw = gatewayURL else { return }
        let ev: [String: JSONValue] = [
            "kind": .string("wheel"),
            "x": .int(frameWidthPx / 2),
            "y": .int(frameHeightPx / 2),
            "deltaX": .int(0),
            "deltaY": .int(deltaY)
        ]
        Task { @MainActor in
            _ = try? await APIClient.shared.controlBrowserTab(
                cascadeId: cascadeId,
                sessionId: sessionId,
                tabId: selectedTabId,
                controlToken: controlToken,
                action: "input_event",
                inputEvent: ev,
                baseURL: gw
            )
            try? await Task.sleep(nanoseconds: 180_000_000)
            await fetchFrameOnce()
        }
    }

    private func sendTypedText() {
        guard let gw = gatewayURL else { return }
        let text = inputTextToSend
        guard !text.isEmpty else { return }
        inputTextToSend = ""
        let ev: [String: JSONValue] = [
            "kind": .string("paste"),
            "text": .string(text)
        ]
        Task { @MainActor in
            _ = try? await APIClient.shared.controlBrowserTab(
                cascadeId: cascadeId,
                sessionId: sessionId,
                tabId: selectedTabId,
                controlToken: controlToken,
                action: "input_event",
                inputEvent: ev,
                baseURL: gw
            )
            try? await Task.sleep(nanoseconds: 200_000_000)
            await fetchFrameOnce()
        }
    }

    private func sendKey(key: String, code: String, keyCode: Int) {
        guard let gw = gatewayURL else { return }
        let events: [[String: JSONValue]] = [
            ["kind": .string("key_down"), "key": .string(key), "code": .string(code), "keyCode": .int(keyCode)],
            ["kind": .string("key_up"), "key": .string(key), "code": .string(code), "keyCode": .int(keyCode)]
        ]
        Task { @MainActor in
            _ = try? await APIClient.shared.controlBrowserTab(
                cascadeId: cascadeId,
                sessionId: sessionId,
                tabId: selectedTabId,
                controlToken: controlToken,
                action: "input_event",
                inputEvents: events,
                baseURL: gw
            )
            try? await Task.sleep(nanoseconds: 200_000_000)
            await fetchFrameOnce()
        }
    }

    @MainActor
    private func flashStatus(_ msg: String) {
        statusBanner = msg
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 2_500_000_000)
            if statusBanner == msg { statusBanner = nil }
        }
    }
}

// MARK: - 2. OAuthHybridSheet (Plugin Auth & MCP OAuth Loopback/External Closure)

public struct OAuthHybridSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL

    public let title: String
    public let authUrl: String
    public let isLoopbackCallback: Bool
    public let mcpServerName: String?
    public let onCompleted: () -> Void

    @State private var callbackURLInput: String = ""
    @State private var authCodeInput: String = ""
    @State private var isSubmitting: Bool = false
    @State private var feedbackMessage: String? = nil
    @State private var isErrorFeedback: Bool = false
    @State private var showBrowserViewer: Bool = false

    public init(
        title: String,
        authUrl: String,
        isLoopbackCallback: Bool,
        mcpServerName: String? = nil,
        onCompleted: @escaping () -> Void
    ) {
        self.title = title
        self.authUrl = authUrl
        self.isLoopbackCallback = isLoopbackCallback
        self.mcpServerName = mcpServerName
        self.onCompleted = onCompleted
    }

    private var gatewayURL: URL? { AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL }

    public var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "账号授权"),
                showBottomDivider: true,
                onDismiss: {
                    onCompleted()
                    dismiss()
                }
            )

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 16) {
                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "授权对象"))
                        OnyxGroupedCard(padding: 14) {
                            VStack(alignment: .leading, spacing: 8) {
                                HStack {
                                    Text(title)
                                        .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                    Spacer()
                                    if isLoopbackCallback {
                                        OnyxMonochromeBadge(String(localized: "本机回环回调"), tone: .semantic(OnyxTheme.warning))
                                    }
                                }
                                Text(authUrl)
                                    .font(OnyxFont.mono(OnyxFont.xs))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                    .lineLimit(3)
                                    .textSelection(.enabled)
                            }
                        }
                    }

                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "推荐授权方式"))
                        OnyxGroupedCard(padding: 14) {
                            VStack(spacing: 10) {
                                if isLoopbackCallback {
                                    Button {
                                        showBrowserViewer = true
                                    } label: {
                                        HStack(spacing: 7) {
                                            Image(systemName: "safari")
                                            Text("在电脑浏览器中接管登录（推荐）")
                                        }
                                    }
                                    .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                                }

                                Button {
                                    if let u = URL(string: authUrl) {
                                        openURL(u)
                                    }
                                } label: {
                                    HStack(spacing: 7) {
                                        Image(systemName: "arrow.up.right.square")
                                        Text("在手机浏览器中打开授权页")
                                    }
                                }
                                .buttonStyle(OnyxSecondaryButtonStyle(compact: false, fullWidth: true))

                                Button {
                                    UIPasteboard.general.string = authUrl
                                    feedbackMessage = String(localized: "已复制授权链接")
                                    isErrorFeedback = false
                                } label: {
                                    HStack(spacing: 7) {
                                        Image(systemName: "doc.on.doc")
                                        Text("复制授权链接")
                                    }
                                }
                                .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: true))
                            }
                        }
                        Text(isLoopbackCallback
                            ? String(localized: "此授权回调指向电脑端 127.0.0.1，推荐直接在电脑内置浏览器中接管登录；也可先在手机浏览器完成登录，再将最后跳转失败的 http://127.0.0.1 链接粘贴到下方转发回电脑端。")
                            : String(localized: "点击上方按钮在系统浏览器完成授权后返回刷新状态即可。"))
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .padding(.horizontal, 4)
                            .padding(.top, 6)
                    }

                    if isLoopbackCallback {
                        VStack(alignment: .leading, spacing: 0) {
                            OnyxSectionHeader(String(localized: "兜底：粘贴本机回调链接转发"))
                            OnyxGroupedCard(padding: 14) {
                                VStack(spacing: 10) {
                                    TextField("粘贴 http://127.0.0.1:... 完整回调链接", text: $callbackURLInput)
                                        .font(OnyxFont.mono(OnyxFont.compact))
                                        .textInputAutocapitalization(.never)
                                        .autocorrectionDisabled()
                                        .onyxInputField()
                                    Button {
                                        submitCallbackForward()
                                    } label: {
                                        if isSubmitting {
                                            ProgressView().tint(OnyxTheme.actionFg).controlSize(.small)
                                        } else {
                                            Text("转发至电脑端完成授权")
                                        }
                                    }
                                    .buttonStyle(OnyxPrimaryButtonStyle(compact: true, fullWidth: true))
                                    .disabled(isSubmitting || callbackURLInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                                }
                            }
                        }
                    }

                    if let srv = mcpServerName, !srv.isEmpty {
                        VStack(alignment: .leading, spacing: 0) {
                            OnyxSectionHeader(String(localized: "或提交授权码 (Authorization Code)"))
                            OnyxGroupedCard(padding: 14) {
                                VStack(spacing: 10) {
                                    TextField("粘贴授权码...", text: $authCodeInput)
                                        .font(OnyxFont.mono(OnyxFont.compact))
                                        .textInputAutocapitalization(.never)
                                        .autocorrectionDisabled()
                                        .onyxInputField()
                                    Button {
                                        submitMcpAuthCode(serverName: srv)
                                    } label: {
                                        Text("提交授权码")
                                    }
                                    .buttonStyle(OnyxPrimaryButtonStyle(compact: true, fullWidth: true))
                                    .disabled(isSubmitting || authCodeInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                                }
                            }
                        }
                    }

                    if let fb = feedbackMessage {
                        OnyxGroupedCard(
                            padding: 12,
                            borderColor: (isErrorFeedback ? OnyxTheme.error : OnyxTheme.success).opacity(0.3),
                            fillColor: (isErrorFeedback ? OnyxTheme.error : OnyxTheme.success).opacity(0.07)
                        ) {
                            Text(fb)
                                .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                .foregroundColor(isErrorFeedback ? OnyxTheme.error : OnyxTheme.success)
                        }
                    }
                }
                .padding(16)
            }
        }
        .onyxSheetSurface()
        .sheet(isPresented: $showBrowserViewer, onDismiss: { onCompleted() }) {
            BrowserViewerSheet(cascadeId: nil, initialNavigateURL: authUrl)
        }
    }

    private func submitCallbackForward() {
        guard let gw = gatewayURL else { return }
        let raw = callbackURLInput.trimmingCharacters(in: .whitespacesAndNewlines)
        isSubmitting = true
        feedbackMessage = nil
        Task { @MainActor in
            defer { isSubmitting = false }
            do {
                let resp = try await APIClient.shared.forwardLoopbackOAuthCallback(callbackUrl: raw, baseURL: gw)
                feedbackMessage = resp.message ?? String(localized: "已转发回调至电脑端")
                isErrorFeedback = false
                onCompleted()
            } catch {
                feedbackMessage = error.localizedDescription
                isErrorFeedback = true
            }
        }
    }

    private func submitMcpAuthCode(serverName: String) {
        guard let gw = gatewayURL else { return }
        let code = authCodeInput.trimmingCharacters(in: .whitespacesAndNewlines)
        isSubmitting = true
        feedbackMessage = nil
        Task { @MainActor in
            defer { isSubmitting = false }
            do {
                try await APIClient.shared.completeMcpOAuth(serverName: serverName, authorizationCode: code, baseURL: gw)
                feedbackMessage = String(localized: "MCP OAuth 授权已完成")
                isErrorFeedback = false
                onCompleted()
            } catch {
                feedbackMessage = error.localizedDescription
                isErrorFeedback = true
            }
        }
    }
}

// MARK: - 3. DesktopUpdateSheet (Host Updates: Antigravity Desktop + mgy Gateway)

public struct DesktopUpdateSheet: View {
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.onyxRadii) private var radii
    public let initialStatus: DesktopUpdateStatus?
    public let initialGatewayStatus: GatewaySelfUpdateStatus?
    public let onStatusUpdated: ((DesktopUpdateStatus?, GatewaySelfUpdateStatus?) -> Void)?

    @State private var status: DesktopUpdateStatus?
    @State private var changelogMarkdown: String = ""
    @State private var isLoading: Bool = true
    @State private var isApplyingDesktop: Bool = false
    @State private var showConfirmDesktopApply: Bool = false
    @State private var desktopMessageText: String? = nil
    @State private var desktopErrorText: String? = nil

    @State private var gatewayStatus: GatewaySelfUpdateStatus?
    @State private var isApplyingGateway: Bool = false
    @State private var isWaitingGatewayReconnect: Bool = false
    @State private var showConfirmGatewayApply: Bool = false
    @State private var gatewayMessageText: String? = nil
    @State private var gatewayErrorText: String? = nil
    @State private var gatewayUnsupported: Bool = false
    @State private var loadTask: Task<Void, Never>? = nil
    @State private var loadGeneration: UInt64 = 0
    @State private var isForcedLoadInFlight: Bool = false
    @State private var gatewayPollTask: Task<Void, Never>? = nil

    public init(
        initialStatus: DesktopUpdateStatus? = nil,
        initialGatewayStatus: GatewaySelfUpdateStatus? = nil,
        onStatusUpdated: ((DesktopUpdateStatus?, GatewaySelfUpdateStatus?) -> Void)? = nil
    ) {
        self.initialStatus = initialStatus
        self.initialGatewayStatus = initialGatewayStatus
        self.onStatusUpdated = onStatusUpdated
        _status = State(initialValue: initialStatus)
        _gatewayStatus = State(initialValue: initialGatewayStatus)
    }

    private var gatewayURL: URL? { AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL }

    private var desktopCurrentVersionDisplay: String {
        if let cur = status?.currentVersion, !cur.isEmpty {
            return "v\(cur)"
        }
        return desktopErrorText != nil ? String(localized: "未连接") : String(localized: "未知")
    }

    private var desktopLatestVersionDisplay: String? {
        guard let latest = status?.latestVersion, !latest.isEmpty else { return nil }
        return "v\(latest)"
    }

    private var gatewayCurrentVersionDisplay: String {
        if let cur = gatewayStatus?.currentVersion, !cur.isEmpty {
            return "v\(cur)"
        }
        return String(localized: "未知")
    }

    private var gatewayLatestVersionDisplay: String? {
        guard let latest = gatewayStatus?.latestVersion, !latest.isEmpty else { return nil }
        return "v\(latest)"
    }

    private var isGatewayBusy: Bool {
        isApplyingGateway || isWaitingGatewayReconnect || (gatewayStatus?.isInProgress == true)
    }

    private var anyHasUpdate: Bool {
        (status?.hasUpdate == true) || (gatewayStatus?.hasUpdate == true)
    }

    private var hasAnyLoadedData: Bool {
        status != nil || gatewayStatus != nil
    }

    private var bothFailed: Bool {
        !isLoading && !hasAnyLoadedData && (desktopErrorText != nil || gatewayErrorText != nil)
    }

    private var heroAccentColor: Color {
        if isLoading && !hasAnyLoadedData { return .secondary }
        if bothFailed { return .orange }
        if anyHasUpdate || isGatewayBusy { return OnyxTheme.primary }
        return .green
    }

    private var heroBadgeSymbol: String? {
        if isLoading && !hasAnyLoadedData { return nil }
        if bothFailed { return "exclamationmark.circle.fill" }
        if anyHasUpdate || isGatewayBusy { return "arrow.down.circle.fill" }
        if hasAnyLoadedData { return "checkmark.circle.fill" }
        return nil
    }

    private var heroTitle: String {
        if isLoading && !hasAnyLoadedData {
            return String(localized: "正在检查更新...")
        }
        if bothFailed {
            return String(localized: "检查更新失败")
        }
        if isWaitingGatewayReconnect {
            return String(localized: "正在重启网关...")
        }
        if anyHasUpdate {
            return String(localized: "发现新版本")
        }
        return String(localized: "已是最新版本")
    }

    private var heroSubtitle: String? {
        if isLoading && !hasAnyLoadedData { return nil }
        if bothFailed { return nil }
        if isWaitingGatewayReconnect {
            return String(localized: "mgy 网关正在重启并恢复连接，请稍候")
        }
        let dUp = status?.hasUpdate == true
        let gUp = gatewayStatus?.hasUpdate == true
        if dUp && gUp {
            return String(localized: "Antigravity 桌面端与 mgy 网关均有新版本")
        }
        if dUp {
            if let latest = desktopLatestVersionDisplay {
                return String(localized: "桌面端可升级至 \(latest)")
            }
            return String(localized: "检测到可用的桌面端新版本")
        }
        if gUp {
            if let latest = gatewayLatestVersionDisplay {
                return String(localized: "mgy 网关可升级至 \(latest)")
            }
            return String(localized: "检测到可用的 mgy 网关新版本")
        }
        if status != nil && gatewayStatus != nil {
            return String(localized: "宿主机 Antigravity 与 mgy 网关均已是最新版本")
        }
        if gatewayStatus != nil {
            return String(localized: "宿主机 mgy 网关已是最新版本")
        }
        if status != nil {
            return String(localized: "宿主机 Antigravity 已是最新版本")
        }
        return nil
    }

    private var gatewayStageDisplayText: String {
        if isWaitingGatewayReconnect {
            return String(localized: "正在重启网关并自动重连...")
        }
        if let msg = gatewayStatus?.stageMessage, !msg.isEmpty {
            return msg
        }
        switch gatewayStatus?.state {
        case "checking":
            return String(localized: "正在检查 mgy 最新版本...")
        case "downloading":
            return String(localized: "正在下载 mgy 新版本...")
        case "verifying":
            return String(localized: "正在校验文件完整性...")
        case "replacing":
            return String(localized: "正在替换网关程序...")
        case "restarting":
            return String(localized: "正在重启网关并自动重连...")
        default:
            return String(localized: "正在更新 mgy 网关...")
        }
    }

    private var cardBorderColor: Color {
        Color.primary.opacity(colorScheme == .dark ? 0.08 : 0.05)
    }

    private var shouldCenterVertically: Bool {
        changelogMarkdown.isEmpty && !anyHasUpdate && !isGatewayBusy
    }

    public var body: some View {
        GeometryReader { proxy in
            ScrollView {
                VStack(spacing: 0) {
                    if shouldCenterVertically {
                        Spacer(minLength: 16)
                    }

                    VStack(spacing: 22) {
                        statusHeroSection

                        if hasAnyLoadedData || !isLoading {
                            desktopSection
                            gatewaySection
                        }

                        if !changelogMarkdown.isEmpty {
                            VStack(alignment: .leading, spacing: 0) {
                                OnyxSectionHeader(String(localized: "桌面端更新日志"))
                                OnyxGroupedCard(padding: 16) {
                                    MarkdownContentView(content: changelogMarkdown)
                                        .frame(maxWidth: .infinity, alignment: .leading)
                                }
                            }
                        }
                    }
                    .frame(maxWidth: 520)

                    if shouldCenterVertically {
                        Spacer(minLength: 24)
                        Spacer(minLength: 16)
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, shouldCenterVertically ? 12 : 20)
                .padding(.bottom, 36)
                .frame(maxWidth: .infinity)
                .frame(minHeight: proxy.size.height)
                .animation(.easeInOut(duration: 0.22), value: shouldCenterVertically)
            }
            .refreshable {
                await runLoadAllUpdates(forceGatewayRefresh: true)
            }
        }
        .background(OnyxTheme.shell.ignoresSafeArea())
        .navigationTitle("宿主机更新")
        .navigationBarTitleDisplayMode(.inline)
        .confirmationDialog("确认更新并重启电脑端 Antigravity？", isPresented: $showConfirmDesktopApply, titleVisibility: .visible) {
            Button("确认更新并重启") {
                Task { await triggerApplyDesktopUpdate() }
            }
            Button("取消", role: .cancel) {}
        } message: {
            Text("电脑端将安装新版本并短暂停机重启，网关会自动重连。")
        }
        .confirmationDialog("确认更新并重启 mgy 网关？", isPresented: $showConfirmGatewayApply, titleVisibility: .visible) {
            Button("确认升级并重启") {
                Task { await triggerApplyGatewayUpdate() }
            }
            Button("取消", role: .cancel) {}
        } message: {
            Text("电脑端将下载校验最新 mgy 网关并重启，期间手机会短暂断开并自动恢复连接。")
        }
        .task {
            if status == nil, let initialStatus { status = initialStatus }
            if gatewayStatus == nil, let initialGatewayStatus { gatewayStatus = initialGatewayStatus }
            await runLoadAllUpdates(forceGatewayRefresh: false)
        }
        .onDisappear {
            loadTask?.cancel()
            loadTask = nil
            isForcedLoadInFlight = false
            gatewayPollTask?.cancel()
            gatewayPollTask = nil
        }
    }

    private var statusHeroSection: some View {
        VStack(spacing: 16) {
            ZStack(alignment: .bottomTrailing) {
                ZStack {
                    Circle()
                        .fill(heroAccentColor.opacity(colorScheme == .dark ? 0.16 : 0.11))
                        .frame(width: 76, height: 76)
                    Circle()
                        .stroke(heroAccentColor.opacity(colorScheme == .dark ? 0.24 : 0.16), lineWidth: 1)
                        .frame(width: 76, height: 76)

                    if (isLoading && !hasAnyLoadedData) || isGatewayBusy {
                        ProgressView()
                            .controlSize(.regular)
                    } else {
                        Image(systemName: "desktopcomputer")
                            .font(.system(size: 30, weight: .medium))
                            .foregroundStyle(anyHasUpdate ? OnyxTheme.primary : Color.primary.opacity(0.88))
                    }
                }

                if let badgeSymbol = heroBadgeSymbol, !isGatewayBusy {
                    Image(systemName: badgeSymbol)
                        .font(.system(size: 21, weight: .semibold))
                        .symbolRenderingMode(.palette)
                        .foregroundStyle(.white, heroAccentColor)
                        .background(
                            Circle()
                                .fill(Color(uiColor: .systemGroupedBackground))
                                .frame(width: 25, height: 25)
                        )
                        .offset(x: 2, y: 2)
                }
            }

            VStack(spacing: 8) {
                Text(heroTitle)
                    .font(.system(size: 20, weight: .semibold))
                    .foregroundColor(.primary)
                    .multilineTextAlignment(.center)

                if let subtitle = heroSubtitle {
                    Text(subtitle)
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                        .multilineTextAlignment(.center)
                        .lineSpacing(3.5)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .padding(.horizontal, 12)
        }
        .frame(maxWidth: .infinity)
        .padding(.bottom, 4)
    }

    private var desktopSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            sectionHeaderRow(
                title: String(localized: "Antigravity 桌面端"),
                badgeText: status?.hasUpdate == true ? String(localized: "有新版") : nil
            )

            OnyxGroupedCard {
                versionRow(
                    title: String(localized: "当前桌面端版本"),
                    value: desktopCurrentVersionDisplay,
                    valueColor: status != nil ? OnyxTheme.inkPrimary : OnyxTheme.inkMuted,
                    valueWeight: .semibold
                )
                if let latest = desktopLatestVersionDisplay {
                    OnyxHairlineDivider(leadingInset: 16)
                    versionRow(
                        title: String(localized: "最新可用版本"),
                        value: latest,
                        valueColor: status?.hasUpdate == true ? OnyxTheme.inkPrimary : OnyxTheme.inkMuted,
                        valueWeight: status?.hasUpdate == true ? .bold : .medium
                    )
                }
            }

            if let running = status?.runningCount, running > 0, status?.hasUpdate == true {
                noticeBanner(
                    icon: "exclamationmark.triangle.fill",
                    color: OnyxTheme.warning,
                    text: String(localized: "当前有 \(running) 个活跃会话正在运行。Antigravity 2.35.1+ 重启后会自动恢复会话，但仍建议等关键操作完成后更新。"),
                    textColor: OnyxTheme.inkMuted
                )
            }

            if let msg = desktopMessageText {
                noticeBanner(icon: "checkmark.circle.fill", color: OnyxTheme.success, text: msg, textColor: OnyxTheme.success)
            }

            if let err = desktopErrorText {
                noticeBanner(icon: "exclamationmark.circle.fill", color: status == nil ? OnyxTheme.warning : OnyxTheme.error, text: err, textColor: status == nil ? OnyxTheme.inkMuted : OnyxTheme.error)
            }

            if status?.hasUpdate == true {
                Button {
                    showConfirmDesktopApply = true
                } label: {
                    HStack(spacing: 8) {
                        if isApplyingDesktop {
                            ProgressView().tint(OnyxTheme.actionFg)
                        }
                        Text(isApplyingDesktop ? String(localized: "正在通知桌面端...") : String(localized: "立即应用更新并重启桌面端"))
                    }
                }
                .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 13))
                .disabled(isApplyingDesktop)
            }
        }
    }

    private var gatewaySection: some View {
        VStack(alignment: .leading, spacing: 10) {
            sectionHeaderRow(
                title: String(localized: "mgy 网关"),
                badgeText: gatewayStatus?.hasUpdate == true ? String(localized: "有新版") : nil
            )

            if gatewayUnsupported {
                noticeBanner(
                    icon: "info.circle.fill",
                    color: OnyxTheme.inkMuted,
                    text: String(localized: "当前网关版本暂不支持远程自更新检测，请在电脑端执行 mgy update 升级。"),
                    textColor: OnyxTheme.inkMuted
                )
            } else {
                OnyxGroupedCard {
                    versionRow(
                        title: String(localized: "当前网关版本"),
                        value: gatewayCurrentVersionDisplay,
                        valueColor: gatewayStatus != nil ? OnyxTheme.inkPrimary : OnyxTheme.inkMuted,
                        valueWeight: .semibold
                    )
                    if let latest = gatewayLatestVersionDisplay {
                        OnyxHairlineDivider(leadingInset: 16)
                        versionRow(
                            title: String(localized: "最新可用版本"),
                            value: latest,
                            valueColor: gatewayStatus?.hasUpdate == true ? OnyxTheme.inkPrimary : OnyxTheme.inkMuted,
                            valueWeight: gatewayStatus?.hasUpdate == true ? .bold : .medium
                        )
                    } else if let checkErr = gatewayStatus?.checkError, !checkErr.isEmpty {
                        OnyxHairlineDivider(leadingInset: 16)
                        versionRow(
                            title: String(localized: "最新可用版本"),
                            value: String(localized: "检测失败"),
                            valueColor: OnyxTheme.warning,
                            valueWeight: .medium
                        )
                    }
                }

                if isGatewayBusy {
                    HStack(spacing: 12) {
                        ProgressView()
                            .controlSize(.small)
                            .tint(OnyxTheme.inkPrimary)
                        Text(gatewayStageDisplayText)
                            .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 13)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(OnyxTheme.surface)
                    .clipShape(RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous)
                            .stroke(OnyxTheme.border, lineWidth: 0.7)
                    )
                }

                if let running = gatewayStatus?.runningCount, running > 0, gatewayStatus?.hasUpdate == true, !isGatewayBusy {
                    noticeBanner(
                        icon: "exclamationmark.triangle.fill",
                        color: OnyxTheme.warning,
                        text: String(localized: "当前有 \(running) 个活跃会话正在运行。重启 mgy 网关会短暂断开重连，不会中断电脑端任务。"),
                        textColor: OnyxTheme.inkMuted
                    )
                }

                if let msg = gatewayMessageText {
                    noticeBanner(icon: "checkmark.circle.fill", color: OnyxTheme.success, text: msg, textColor: OnyxTheme.success)
                }

                if let err = gatewayErrorText {
                    noticeBanner(icon: "exclamationmark.circle.fill", color: OnyxTheme.error, text: err, textColor: OnyxTheme.error)
                }

                if gatewayStatus?.hasUpdate == true && !isGatewayBusy {
                    if gatewayStatus?.canSelfUpdate == true {
                        Button {
                            showConfirmGatewayApply = true
                        } label: {
                            Text(String(localized: "升级并重启 mgy 网关"))
                        }
                        .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 13))
                    } else {
                        let reason = gatewayStatus?.cannotUpdateReason?.trimmingCharacters(in: .whitespacesAndNewlines)
                        noticeBanner(
                            icon: "terminal.fill",
                            color: OnyxTheme.warning,
                            text: (reason?.isEmpty == false ? reason! : String(localized: "当前安装环境不支持一键覆盖，请在电脑端执行 mgy update 升级。")),
                            textColor: OnyxTheme.inkMuted
                        )
                    }
                }
            }
        }
    }

    private func sectionHeaderRow(title: String, badgeText: String?) -> some View {
        HStack(spacing: 8) {
            Text(title)
                .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                .foregroundColor(OnyxTheme.inkMuted)
            if let badge = badgeText {
                OnyxMonochromeBadge(badge, tone: .inverted)
            }
            Spacer()
        }
        .padding(.horizontal, 4)
    }

    private func noticeBanner(icon: String, color: Color, text: String, textColor: Color) -> some View {
        HStack(alignment: .top, spacing: 10) {
            Image(systemName: icon)
                .font(.system(size: 15))
                .foregroundColor(color)
                .padding(.top, 1)
            Text(text)
                .font(.system(size: 14, weight: textColor == .green ? .medium : .regular))
                .foregroundColor(textColor)
                .lineSpacing(3)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 13)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(color.opacity(colorScheme == .dark ? 0.14 : 0.10))
        .clipShape(RoundedRectangle(cornerRadius: radii.cardRadius, style: .continuous))
    }

    private func versionRow(
        title: String,
        value: String,
        valueColor: Color,
        valueWeight: Font.Weight
    ) -> some View {
        HStack(spacing: 12) {
            Text(title)
                .font(.system(size: 15))
                .foregroundColor(.secondary)
            Spacer(minLength: 12)
            Text(value)
                .font(OnyxFont.sans(OnyxFont.md, weight: valueWeight))
                .monospacedDigit()
                .foregroundColor(valueColor)
        }
        .padding(.horizontal, 18)
        .padding(.vertical, 15)
    }

    @MainActor
    private func runLoadAllUpdates(forceGatewayRefresh: Bool) async {
        if let existing = loadTask {
            if !forceGatewayRefresh || isForcedLoadInFlight {
                await existing.value
                return
            }
            existing.cancel()
            loadTask = nil
            isForcedLoadInFlight = false
        }

        let generation = loadGeneration &+ 1
        loadGeneration = generation
        isForcedLoadInFlight = forceGatewayRefresh

        // Run inside an independent Task so SwiftUI cancelling `.refreshable` or transient
        // sheet/navigation gestures cannot abort in-flight host-update requests.
        let task = Task { @MainActor in
            await performLoadAllUpdates(forceGatewayRefresh: forceGatewayRefresh, generation: generation)
        }
        loadTask = task
        await task.value
    }

    @MainActor
    private func performLoadAllUpdates(forceGatewayRefresh: Bool, generation: UInt64) async {
        defer {
            if loadGeneration == generation {
                isLoading = false
                loadTask = nil
                isForcedLoadInFlight = false
            }
        }
        guard let gw = gatewayURL else {
            return
        }
        isLoading = true
        desktopErrorText = nil
        gatewayErrorText = nil

        async let desktopTask: Void = loadDesktopUpdate(gw: gw, generation: generation)
        async let gatewayTask: Void = loadGatewayUpdate(gw: gw, refresh: forceGatewayRefresh, generation: generation)
        _ = await (desktopTask, gatewayTask)

        guard loadGeneration == generation, !Task.isCancelled else { return }
        onStatusUpdated?(status, gatewayStatus)
    }

    @MainActor
    private func loadDesktopUpdate(gw: URL, generation: UInt64) async {
        do {
            let st = try await APIClient.shared.fetchDesktopUpdateStatus(baseURL: gw)
            guard loadGeneration == generation, !Task.isCancelled else { return }
            status = st
            desktopErrorText = nil
            let targetVer = (st.latestVersion?.isEmpty == false ? st.latestVersion : st.currentVersion)
            if let cl = try? await APIClient.shared.fetchDesktopChangelog(version: targetVer, baseURL: gw),
               loadGeneration == generation,
               !Task.isCancelled,
               let md = cl.markdown, !md.isEmpty {
                changelogMarkdown = md
            }
        } catch {
            if isRequestCancellation(error) || loadGeneration != generation { return }
            desktopErrorText = error.localizedDescription
        }
    }

    @MainActor
    private func loadGatewayUpdate(gw: URL, refresh: Bool, generation: UInt64) async {
        do {
            let gSt = try await APIClient.shared.fetchGatewaySelfUpdateStatus(baseURL: gw, refresh: refresh)
            guard loadGeneration == generation, !Task.isCancelled else { return }
            gatewayUnsupported = false
            gatewayStatus = gSt
            gatewayErrorText = nil
            if gSt.state == "failed", let err = gSt.error, !err.isEmpty {
                gatewayErrorText = err
            }
            if gSt.isInProgress {
                startPollingGatewayUpdate(
                    gw: gw,
                    previousVersion: gSt.currentVersion ?? "",
                    expectedVersion: gSt.targetVersion ?? gSt.latestVersion
                )
            }
        } catch let apiErr as APIError {
            if Task.isCancelled || loadGeneration != generation { return }
            if case .serverError(let code, _) = apiErr, code == 404 {
                gatewayUnsupported = true
            } else {
                gatewayErrorText = apiErr.localizedDescription
            }
        } catch {
            if isRequestCancellation(error) || loadGeneration != generation { return }
            gatewayErrorText = error.localizedDescription
        }
    }

    @MainActor
    private func triggerApplyDesktopUpdate() async {
        guard let gw = gatewayURL else { return }
        isApplyingDesktop = true
        desktopErrorText = nil
        defer { isApplyingDesktop = false }
        do {
            let resp = try await APIClient.shared.applyDesktopUpdate(baseURL: gw)
            desktopMessageText = resp.message ?? String(localized: "已通知桌面端应用更新并重启")
        } catch {
            if isRequestCancellation(error) { return }
            desktopErrorText = error.localizedDescription
        }
    }

    @MainActor
    private func triggerApplyGatewayUpdate() async {
        guard let gw = gatewayURL else { return }
        isApplyingGateway = true
        gatewayErrorText = nil
        gatewayMessageText = nil
        let prevVer = gatewayStatus?.currentVersion ?? ""
        let expectedVer = gatewayStatus?.latestVersion
        do {
            let resp = try await APIClient.shared.applyGatewaySelfUpdate(baseURL: gw)
            if resp.ok == false {
                isApplyingGateway = false
                gatewayErrorText = resp.error ?? String(localized: "触发 mgy 网关更新失败")
                return
            }
            startPollingGatewayUpdate(gw: gw, previousVersion: prevVer, expectedVersion: expectedVer)
        } catch {
            isApplyingGateway = false
            if isRequestCancellation(error) { return }
            gatewayErrorText = error.localizedDescription
        }
    }

    @MainActor
    private func startPollingGatewayUpdate(gw: URL, previousVersion: String, expectedVersion: String?) {
        gatewayPollTask?.cancel()
        gatewayPollTask = Task { @MainActor in
            var sawRestarting = (gatewayStatus?.state == "restarting")
            var consecutiveErrors = 0
            let maxAttempts = 180 // up to ~3.5 minutes for slow downloads + restart

            for _ in 0..<maxAttempts {
                if Task.isCancelled { return }
                try? await Task.sleep(nanoseconds: 1_200_000_000)
                if Task.isCancelled { return }

                // Dynamically read the latest active gateway URL on every poll so a gateway restart that
                // migrates from a legacy Cloudflare tunnel to the E2EE relay pool (or another VPS) heals cleanly.
                let pollBaseURL = gatewayURL ?? gw
                do {
                    let st = try await APIClient.shared.fetchGatewaySelfUpdateStatus(baseURL: pollBaseURL, refresh: false)
                    consecutiveErrors = 0
                    gatewayStatus = st

                    if st.state == "restarting" {
                        sawRestarting = true
                        isWaitingGatewayReconnect = true
                        continue
                    }

                    if st.isInProgress {
                        continue
                    }

                    if st.state == "failed" {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayErrorText = st.error ?? String(localized: "mgy 网关更新失败")
                        onStatusUpdated?(status, st)
                        return
                    }

                    let cur = st.currentVersion ?? ""
                    let versionChanged = !cur.isEmpty && !previousVersion.isEmpty && cur != previousVersion
                    let reachedExpected = !(expectedVersion ?? "").isEmpty && cur == expectedVersion
                    if sawRestarting || versionChanged || reachedExpected || st.state == "completed" {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        if !cur.isEmpty && (versionChanged || reachedExpected || sawRestarting) {
                            gatewayMessageText = String(localized: "mgy 网关已升级至 v\(cur)")
                        } else {
                            gatewayMessageText = st.stageMessage ?? String(localized: "mgy 网关更新完成")
                        }
                        let refreshBaseURL = gatewayURL ?? pollBaseURL
                        if let refreshed = try? await APIClient.shared.fetchGatewaySelfUpdateStatus(baseURL: refreshBaseURL, refresh: true) {
                            gatewayStatus = refreshed
                            onStatusUpdated?(status, refreshed)
                        } else {
                            onStatusUpdated?(status, st)
                        }
                        return
                    }
                } catch {
                    if isRequestCancellation(error) { return }
                    consecutiveErrors += 1
                    if consecutiveErrors % 3 == 0 {
                        _ = await ConnectionManager.shared.probeEndpoints()
                    }
                    // After entering restarting (or during binary swap), brief network disconnects are expected.
                    if sawRestarting || isApplyingGateway {
                        isWaitingGatewayReconnect = true
                        if consecutiveErrors >= 35 {
                            isApplyingGateway = false
                            isWaitingGatewayReconnect = false
                            gatewayErrorText = String(localized: "网关重启重连超时，请下拉刷新检查状态")
                            return
                        }
                    } else if consecutiveErrors >= 5 {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayErrorText = error.localizedDescription
                        return
                    }
                }
            }

            isApplyingGateway = false
            isWaitingGatewayReconnect = false
            gatewayErrorText = String(localized: "等待更新超时，请下拉刷新检查当前版本")
        }
    }
}

// MARK: - 4. WorkspaceSearchTabView (Embedded inside CascadeChangesSheet)

public struct WorkspaceSearchTabView: View {
    @Environment(\.onyxRadii) private var radii
    public enum Mode: String, CaseIterable {
        case code = "代码"
        case files = "文件"
    }

    public let cascadeId: String
    public let mode: Mode

    @State private var query: String = ""
    @State private var isRegex: Bool = false
    @State private var caseSensitive: Bool = false
    @State private var isSearching: Bool = false
    @State private var codeHits: [CodeSearchHit] = []
    @State private var fileHits: [FileSearchHit] = []
    @State private var errorMessage: String? = nil
    @State private var previewData: PreviewFilePayload? = nil

    private struct PreviewFilePayload: Identifiable {
        let id = UUID()
        let title: String
        let uri: String
        let highlightLine: Int?
        var content: String
        var isLoading: Bool
        var error: String?
    }

    public init(cascadeId: String, mode: Mode) {
        self.cascadeId = cascadeId
        self.mode = mode
    }

    private var gatewayURL: URL? { AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL }

    public var body: some View {
        VStack(spacing: 0) {
            VStack(spacing: 8) {
                HStack(spacing: 8) {
                    Image(systemName: "magnifyingglass")
                        .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                        .foregroundColor(OnyxTheme.inkMuted)
                    TextField(mode == .code ? String(localized: "搜索项目代码关键词...") : String(localized: "按路径或文件名搜索..."), text: $query)
                        .font(OnyxFont.sans(OnyxFont.base))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .submitLabel(.search)
                        .onSubmit { runSearch() }
                    if !query.isEmpty {
                        Button {
                            query = ""
                            codeHits = []
                            fileHits = []
                        } label: {
                            Image(systemName: "xmark.circle.fill")
                                .font(OnyxFont.sans(OnyxFont.base))
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                        .buttonStyle(.plain)
                    }
                    Button("搜索") { runSearch() }
                        .buttonStyle(OnyxPrimaryButtonStyle(compact: true, fullWidth: false))
                        .disabled(isSearching || (mode == .code && query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty))
                }
                .padding(.leading, 12)
                .padding(.trailing, 6)
                .padding(.vertical, 6)
                .background(
                    RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                        .fill(OnyxTheme.surface)
                )
                .overlay(
                    RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                        .stroke(OnyxTheme.outlineBorder, lineWidth: 0.8)
                )

                if mode == .code {
                    HStack(spacing: 8) {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            isRegex.toggle()
                        } label: {
                            Text("正则")
                                .font(OnyxFont.sans(OnyxFont.sm, weight: isRegex ? .semibold : .medium))
                                .foregroundColor(isRegex ? OnyxTheme.actionFg : OnyxTheme.inkSecondary)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 5)
                                .background(
                                    RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                        .fill(isRegex ? OnyxTheme.actionBg : OnyxTheme.surface)
                                )
                                .overlay(
                                    RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                        .stroke(isRegex ? Color.clear : OnyxTheme.outlineBorder, lineWidth: 0.75)
                                )
                        }
                        .buttonStyle(.plain)

                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            caseSensitive.toggle()
                        } label: {
                            Text("区分大小写")
                                .font(OnyxFont.sans(OnyxFont.sm, weight: caseSensitive ? .semibold : .medium))
                                .foregroundColor(caseSensitive ? OnyxTheme.actionFg : OnyxTheme.inkSecondary)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 5)
                                .background(
                                    RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                        .fill(caseSensitive ? OnyxTheme.actionBg : OnyxTheme.surface)
                                )
                                .overlay(
                                    RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                        .stroke(caseSensitive ? Color.clear : OnyxTheme.outlineBorder, lineWidth: 0.75)
                                )
                        }
                        .buttonStyle(.plain)
                        Spacer()
                        if !codeHits.isEmpty {
                            Text("\(codeHits.count) 条命中")
                                .font(OnyxFont.sans(OnyxFont.sm))
                                .monospacedDigit()
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                    }
                }
            }
            .padding(.horizontal, 16)
            .padding(.bottom, 10)

            OnyxHairlineDivider()

            if isSearching {
                VStack(spacing: 10) {
                    ProgressView()
                    Text("正在检索工作区...")
                        .font(OnyxFont.sans(OnyxFont.compact))
                        .foregroundColor(OnyxTheme.inkMuted)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let err = errorMessage {
                VStack(spacing: 8) {
                    Image(systemName: "exclamationmark.triangle")
                        .font(OnyxFont.sans(24, weight: .light))
                        .foregroundColor(OnyxTheme.warning)
                    Text(err)
                        .font(OnyxFont.sans(OnyxFont.compact))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .multilineTextAlignment(.center)
                }
                .padding(24)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if mode == .code {
                if codeHits.isEmpty {
                    emptyHint(query.isEmpty ? String(localized: "输入关键词检索工作区代码") : String(localized: "未找到匹配代码"))
                } else {
                    ScrollView(showsIndicators: false) {
                        OnyxGroupedCard {
                            ForEach(Array(codeHits.enumerated()), id: \.element.id) { idx, hit in
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    openFilePreview(title: hit.relativePath, uri: hit.uri, line: hit.lineNumber)
                                } label: {
                                    VStack(alignment: .leading, spacing: 4) {
                                        HStack(spacing: 8) {
                                            Text(hit.relativePath)
                                                .font(OnyxFont.mono(OnyxFont.compact, weight: .semibold))
                                                .foregroundColor(OnyxTheme.inkPrimary)
                                                .lineLimit(1)
                                                .truncationMode(.middle)
                                            Spacer()
                                            OnyxMonochromeBadge("L\(hit.lineNumber)", tone: .muted, isCapsule: false, isMonospaced: true)
                                        }
                                        Text(hit.snippet.trimmingCharacters(in: .whitespaces))
                                            .font(OnyxFont.mono(OnyxFont.sm))
                                            .foregroundColor(OnyxTheme.inkSecondary)
                                            .lineLimit(2)
                                    }
                                    .padding(.horizontal, 14)
                                    .padding(.vertical, 11)
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                                if idx < codeHits.count - 1 {
                                    OnyxHairlineDivider(leadingInset: 14)
                                }
                            }
                        }
                        .padding(.horizontal, 16)
                        .padding(.vertical, 12)
                    }
                }
            } else {
                if fileHits.isEmpty {
                    emptyHint(query.isEmpty ? String(localized: "点击搜索浏览或按文件名定位") : String(localized: "未找到匹配文件"))
                } else {
                    ScrollView(showsIndicators: false) {
                        OnyxGroupedCard {
                            ForEach(Array(fileHits.enumerated()), id: \.element.id) { idx, hit in
                                Button {
                                    if hit.isDirectory != true {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        openFilePreview(title: hit.relativePath, uri: hit.uri, line: nil)
                                    }
                                } label: {
                                    HStack(spacing: 10) {
                                        Image(systemName: hit.isDirectory == true ? "folder" : "doc.text")
                                            .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                                            .foregroundColor(OnyxTheme.inkSecondary)
                                            .frame(width: 20, alignment: .center)
                                        Text(hit.relativePath)
                                            .font(OnyxFont.mono(OnyxFont.compact))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                            .lineLimit(1)
                                            .truncationMode(.middle)
                                        Spacer(minLength: 6)
                                        if hit.isDirectory != true {
                                            Image(systemName: "chevron.right")
                                                .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                                .foregroundColor(OnyxTheme.inkMuted.opacity(0.65))
                                        }
                                    }
                                    .padding(.horizontal, 14)
                                    .padding(.vertical, 12)
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                                if idx < fileHits.count - 1 {
                                    OnyxHairlineDivider(leadingInset: 44)
                                }
                            }
                        }
                        .padding(.horizontal, 16)
                        .padding(.vertical, 12)
                    }
                }
            }
        }
        .sheet(item: $previewData) { item in
            VStack(spacing: 0) {
                OnyxSheetHeader(
                    title: (item.title as NSString).lastPathComponent,
                    subtitle: item.title,
                    subtitleMonospaced: true,
                    showBottomDivider: true,
                    onDismiss: { previewData = nil }
                )

                Group {
                    if item.isLoading {
                        VStack(spacing: 10) {
                            ProgressView()
                            Text("正在读取文件...")
                                .font(OnyxFont.sans(OnyxFont.compact))
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                    } else if let err = item.error {
                        Text(err)
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .padding(24)
                            .frame(maxWidth: .infinity, maxHeight: .infinity)
                    } else {
                        ScrollView([.vertical, .horizontal]) {
                            VStack(alignment: .leading, spacing: 2) {
                                let lines = item.content.components(separatedBy: .newlines)
                                ForEach(Array(lines.enumerated()), id: \.offset) { idx, line in
                                    let lineNo = idx + 1
                                    let isTarget = item.highlightLine == lineNo
                                    HStack(alignment: .top, spacing: 10) {
                                        Text("\(lineNo)")
                                            .font(OnyxFont.mono(OnyxFont.xs))
                                            .foregroundColor(isTarget ? OnyxTheme.warning : OnyxTheme.inkMuted)
                                            .frame(width: 36, alignment: .trailing)
                                        Text(line.isEmpty ? " " : line)
                                            .font(OnyxFont.mono(OnyxFont.sm))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                            .textSelection(.enabled)
                                    }
                                    .padding(.horizontal, 12)
                                    .padding(.vertical, 1.5)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                    .background(isTarget ? OnyxTheme.warning.opacity(0.14) : Color.clear)
                                }
                            }
                            .padding(.vertical, 12)
                        }
                        .background(OnyxTheme.surface)
                    }
                }
            }
            .onyxSheetSurface()
        }
    }

    private func emptyHint(_ text: String) -> some View {
        VStack(spacing: 10) {
            Image(systemName: mode == .code ? "doc.text.magnifyingglass" : "folder.badge.questionmark")
                .font(OnyxFont.sans(28, weight: .light))
                .foregroundColor(OnyxTheme.inkMuted)
            Text(text)
                .font(OnyxFont.sans(OnyxFont.base))
                .foregroundColor(OnyxTheme.inkMuted)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func runSearch() {
        guard let gw = gatewayURL, !cascadeId.isEmpty else { return }
        isSearching = true
        errorMessage = nil
        Task { @MainActor in
            defer { isSearching = false }
            do {
                if mode == .code {
                    codeHits = try await APIClient.shared.searchWorkspaceCode(
                        cascadeId: cascadeId,
                        query: query,
                        isRegex: isRegex,
                        caseSensitive: caseSensitive,
                        baseURL: gw
                    )
                } else {
                    fileHits = try await APIClient.shared.searchWorkspaceFiles(
                        cascadeId: cascadeId,
                        query: query,
                        baseURL: gw
                    )
                }
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    private func openFilePreview(title: String, uri: String, line: Int?) {
        guard let gw = gatewayURL else { return }
        let payload = PreviewFilePayload(title: title, uri: uri, highlightLine: line, content: "", isLoading: true, error: nil)
        previewData = payload
        Task { @MainActor in
            do {
                let resp = try await APIClient.shared.fetchFileContent(uri: uri, baseURL: gw)
                if previewData?.id == payload.id {
                    previewData = PreviewFilePayload(title: title, uri: uri, highlightLine: line, content: resp.content, isLoading: false, error: nil)
                }
            } catch {
                if previewData?.id == payload.id {
                    previewData = PreviewFilePayload(title: title, uri: uri, highlightLine: line, content: "", isLoading: false, error: error.localizedDescription)
                }
            }
        }
    }
}

// MARK: - 5. ArtifactSnapshotsSheet (Artifact Version History)

public struct ArtifactSnapshotsSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii
    public let snapshots: [ArtifactSnapshotItem]
    public let onSelectSnapshot: (ArtifactSnapshotItem) -> Void

    @State private var selectedIndex: Int = 0

    public init(snapshots: [ArtifactSnapshotItem], onSelectSnapshot: @escaping (ArtifactSnapshotItem) -> Void) {
        self.snapshots = snapshots
        self.onSelectSnapshot = onSelectSnapshot
        _selectedIndex = State(initialValue: max(0, snapshots.count - 1))
    }

    public var body: some View {
            VStack(spacing: 0) {
                OnyxSheetHeader(
                    title: String(localized: "历史版本 (\(snapshots.count))"),
                    showBottomDivider: true,
                    onDismiss: { dismiss() }
                )

                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(Array(snapshots.enumerated()), id: \.element.id) { idx, snap in
                            let isSelected = idx == selectedIndex
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                selectedIndex = idx
                            } label: {
                                VStack(alignment: .leading, spacing: 2) {
                                    Text("v\(snap.index)")
                                        .font(OnyxFont.mono(OnyxFont.compact, weight: .bold))
                                    if let ts = snap.lastEdited, !ts.isEmpty {
                                        Text(String(ts.prefix(16)).replacingOccurrences(of: "T", with: " "))
                                            .font(OnyxFont.sans(OnyxFont.xs))
                                            .monospacedDigit()
                                            .foregroundColor(isSelected ? OnyxTheme.actionFg.opacity(0.8) : OnyxTheme.inkMuted)
                                    }
                                }
                                .padding(.horizontal, 12)
                                .padding(.vertical, 8)
                                .background(
                                    RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                        .fill(isSelected ? OnyxTheme.actionBg : OnyxTheme.surface)
                                )
                                .overlay(
                                    RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                        .stroke(isSelected ? Color.clear : OnyxTheme.border, lineWidth: 0.8)
                                )
                                .foregroundColor(isSelected ? OnyxTheme.actionFg : OnyxTheme.inkPrimary)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 10)
                }

                OnyxHairlineDivider()

                if snapshots.indices.contains(selectedIndex) {
                    let snap = snapshots[selectedIndex]
                    ScrollView(showsIndicators: false) {
                        VStack(alignment: .leading, spacing: 12) {
                            if let summary = snap.summary, !summary.isEmpty {
                                OnyxGroupedCard(padding: 12, fillColor: OnyxTheme.frame) {
                                    Text(summary)
                                        .font(OnyxFont.sans(OnyxFont.compact))
                                        .foregroundColor(OnyxTheme.inkSecondary)
                                }
                            }
                            MarkdownContentView(content: snap.content)
                        }
                        .padding(16)
                    }
                    .background(OnyxTheme.surface)
                }
            }
            .safeAreaInset(edge: .bottom, spacing: 0) {
                if snapshots.indices.contains(selectedIndex) {
                    OnyxBottomActionBar {
                        Button("预览此版本") {
                            onSelectSnapshot(snapshots[selectedIndex])
                            dismiss()
                        }
                        .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                    }
                }
            }
            .onyxSheetSurface()
    }
}

// MARK: - 6. RemoteSSHSectionView (Embedded inside NewConversationSheet)

public struct RemoteSSHSectionView: View {
    @Environment(\.onyxRadii) private var radii
    public let onConnectedChanged: () -> Void

    @State private var remotes: [RemoteHostDescriptor] = []
    @State private var connectedIds: Set<String> = []
    @State private var activeJob: RemoteConnectJob? = nil
    @State private var pollTask: Task<Void, Never>? = nil
    @State private var promptInput: String = ""
    @State private var showPromptSecretPlaintext: Bool = false
    @State private var isSubmittingPrompt: Bool = false
    @State private var promptError: String? = nil
    @State private var showAddRemoteSheet: Bool = false
    @State private var newName: String = ""
    @State private var newHost: String = ""
    @State private var newUser: String = ""
    @State private var newPort: String = "22"
    @State private var addRemoteError: String? = nil
    @State private var isSavingRemote: Bool = false
    @State private var isLoading: Bool = false
    @State private var feedbackError: String? = nil

    public init(onConnectedChanged: @escaping () -> Void) {
        self.onConnectedChanged = onConnectedChanged
    }

    private var gatewayURL: URL? { AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL }

    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(String(localized: "SSH 远端主机")) {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    addRemoteError = nil
                    showAddRemoteSheet = true
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "plus")
                            .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                        Text("添加主机")
                    }
                }
                .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: false))
            }

            if let err = feedbackError {
                Text(err)
                    .font(OnyxFont.sans(OnyxFont.sm))
                    .foregroundColor(OnyxTheme.warning)
                    .padding(.horizontal, 4)
                    .padding(.bottom, 8)
            }

            if let job = activeJob, job.done != true {
                OnyxGroupedCard(padding: 12) {
                    HStack(spacing: 10) {
                        ProgressView().controlSize(.small)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(job.name ?? "SSH")
                                .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkPrimary)
                            Text(job.message ?? String(localized: "正在连接..."))
                                .font(OnyxFont.sans(OnyxFont.sm))
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                        Spacer()
                    }
                }
                .padding(.bottom, 8)
            }

            OnyxGroupedCard {
                if remotes.isEmpty && !isLoading {
                    Text("未发现 ~/.ssh/config 或已保存的远端主机，轻点右上角「添加主机」即可配置。")
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .padding(14)
                } else {
                    ForEach(Array(remotes.enumerated()), id: \.element.id) { idx, remote in
                        let isConn = isRemoteConnected(remote)
                        HStack(spacing: 12) {
                            Image(systemName: "server.rack")
                                .font(OnyxFont.sans(OnyxFont.md, weight: .regular))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .frame(width: 22, alignment: .center)

                            VStack(alignment: .leading, spacing: 3) {
                                HStack(spacing: 7) {
                                    Text(remote.displayName)
                                        .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                        .lineLimit(1)
                                    if isConn {
                                        HStack(spacing: 4) {
                                            Circle()
                                                .fill(OnyxTheme.success)
                                                .frame(width: 6, height: 6)
                                            Text("已连接")
                                                .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                                .foregroundColor(OnyxTheme.success)
                                        }
                                    }
                                }
                                if !remote.hostSummary.isEmpty {
                                    Text(remote.hostSummary)
                                        .font(OnyxFont.mono(OnyxFont.xs))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                        .lineLimit(1)
                                }
                            }

                            Spacer(minLength: 8)

                            if isConn {
                                Button("断开") {
                                    disconnect(remote)
                                }
                                .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: false, foreground: OnyxTheme.warning))
                            } else {
                                Button("连接") {
                                    connect(remote)
                                }
                                .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: false))
                                .disabled(activeJob?.done == false)
                            }
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 12)

                        if idx < remotes.count - 1 {
                            OnyxHairlineDivider(leadingInset: 46)
                        }
                    }
                }
            }
        }
        .task { await loadRemotes() }
        .onDisappear { pollTask?.cancel() }
        .sheet(
            isPresented: Binding(
                get: { activeJob?.status == "prompt" && activeJob?.prompt != nil },
                set: { presented in
                    if !presented && !isSubmittingPrompt {
                        cancelActivePrompt()
                    }
                }
            )
        ) {
            let promptMsg = activeJob?.prompt?.message ?? String(localized: "SSH 认证提示")
            let isSecret = isCurrentPromptSecret
            let canSubmitPrompt = isSecret
                ? !promptInput.isEmpty
                : !promptInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty

            VStack(spacing: 0) {
                OnyxSheetHeader(
                    title: String(localized: "SSH 认证提示"),
                    doneTitle: String(localized: "取消"),
                    onDismiss: {
                        if !isSubmittingPrompt { cancelActivePrompt() }
                    }
                )

                ScrollView(showsIndicators: false) {
                    VStack(alignment: .leading, spacing: 14) {
                        OnyxGroupedCard(padding: 14) {
                            VStack(alignment: .leading, spacing: 8) {
                                if let hostLabel = activeJob?.name, !hostLabel.isEmpty {
                                    HStack(spacing: 8) {
                                        Image(systemName: "terminal")
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                        Text(hostLabel)
                                            .font(OnyxFont.mono(OnyxFont.base, weight: .semibold))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                    }
                                }
                                Text(promptMsg)
                                    .font(OnyxFont.sans(OnyxFont.compact))
                                    .foregroundColor(OnyxTheme.inkSecondary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }

                        OnyxGroupedCard(padding: 14) {
                            VStack(alignment: .leading, spacing: 10) {
                                HStack(spacing: 8) {
                                    Group {
                                        if isSecret && !showPromptSecretPlaintext {
                                            SecureField(String(localized: "输入密码或密钥口令"), text: $promptInput)
                                        } else {
                                            TextField(
                                                isSecret ? String(localized: "输入密码或密钥口令") : String(localized: "输入响应（如 yes）"),
                                                text: $promptInput
                                            )
                                        }
                                    }
                                    .font(OnyxFont.sans(OnyxFont.base))
                                    .textInputAutocapitalization(.never)
                                    .autocorrectionDisabled()
                                    .disabled(isSubmittingPrompt)
                                    .submitLabel(.done)
                                    .onSubmit {
                                        if canSubmitPrompt && !isSubmittingPrompt {
                                            submitPrompt()
                                        } else if !canSubmitPrompt {
                                            promptError = String(localized: "请输入认证信息")
                                        }
                                    }
                                    .onChange(of: promptInput) { _, _ in
                                        if promptError != nil { promptError = nil }
                                    }

                                    if isSecret {
                                        Button {
                                            showPromptSecretPlaintext.toggle()
                                        } label: {
                                            Image(systemName: showPromptSecretPlaintext ? "eye.slash" : "eye")
                                                .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                                .foregroundColor(OnyxTheme.inkMuted)
                                                .frame(width: 28, height: 28)
                                        }
                                        .buttonStyle(.plain)
                                        .disabled(isSubmittingPrompt)
                                    }
                                }
                                .onyxInputField()

                                if let promptErr = promptError, !promptErr.isEmpty {
                                    HStack(alignment: .top, spacing: 6) {
                                        Image(systemName: "exclamationmark.triangle")
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .foregroundColor(OnyxTheme.error)
                                        Text(promptErr)
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .foregroundColor(OnyxTheme.error)
                                    }
                                }
                            }
                        }
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 8)
                }
            }
            .safeAreaInset(edge: .bottom, spacing: 0) {
                OnyxBottomActionBar {
                    Button {
                        submitPrompt()
                    } label: {
                        if isSubmittingPrompt {
                            HStack(spacing: 6) {
                                ProgressView().tint(OnyxTheme.actionFg).controlSize(.small)
                                Text(String(localized: "提交中..."))
                            }
                        } else {
                            Text("提交认证")
                        }
                    }
                    .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                    .disabled(!canSubmitPrompt || isSubmittingPrompt)
                }
            }
            .onyxSheetSurface()
            .presentationDetents([.medium, .large])
            .interactiveDismissDisabled(isSubmittingPrompt)
        }
        .sheet(isPresented: $showAddRemoteSheet) {
            VStack(spacing: 0) {
                OnyxSheetHeader(
                    title: String(localized: "添加 SSH 主机"),
                    doneTitle: String(localized: "取消"),
                    onDismiss: {
                        if !isSavingRemote {
                            addRemoteError = nil
                            showAddRemoteSheet = false
                        }
                    }
                )

                ScrollView(showsIndicators: false) {
                    VStack(alignment: .leading, spacing: 14) {
                        OnyxGroupedCard(padding: 14) {
                            VStack(spacing: 10) {
                                TextField("显示名称（如 gpu-box）", text: $newName)
                                    .font(OnyxFont.sans(OnyxFont.base))
                                    .textInputAutocapitalization(.never)
                                    .onyxInputField()
                                TextField("主机地址（IP 或域名）", text: $newHost)
                                    .font(OnyxFont.mono(OnyxFont.compact))
                                    .textInputAutocapitalization(.never)
                                    .autocorrectionDisabled()
                                    .onyxInputField()
                                    .onChange(of: newHost) { _, _ in
                                        if addRemoteError != nil { addRemoteError = nil }
                                    }
                                TextField("用户名（可选）", text: $newUser)
                                    .font(OnyxFont.mono(OnyxFont.compact))
                                    .textInputAutocapitalization(.never)
                                    .autocorrectionDisabled()
                                    .onyxInputField()
                                TextField("端口（默认 22）", text: $newPort)
                                    .font(OnyxFont.mono(OnyxFont.compact))
                                    .keyboardType(.numberPad)
                                    .onyxInputField()
                                    .onChange(of: newPort) { _, _ in
                                        if addRemoteError != nil { addRemoteError = nil }
                                    }
                            }
                        }

                        if let addErr = addRemoteError, !addErr.isEmpty {
                            OnyxGroupedCard(padding: 12, borderColor: OnyxTheme.error.opacity(0.3), fillColor: OnyxTheme.error.opacity(0.07)) {
                                HStack(alignment: .top, spacing: 6) {
                                    Image(systemName: "exclamationmark.triangle")
                                        .font(OnyxFont.sans(OnyxFont.sm))
                                        .foregroundColor(OnyxTheme.error)
                                    Text(addErr)
                                        .font(OnyxFont.sans(OnyxFont.sm))
                                        .foregroundColor(OnyxTheme.error)
                                }
                            }
                        }
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 8)
                }
            }
            .safeAreaInset(edge: .bottom, spacing: 0) {
                OnyxBottomActionBar {
                    Button {
                        saveNewRemote()
                    } label: {
                        if isSavingRemote {
                            ProgressView().tint(OnyxTheme.actionFg).controlSize(.small)
                        } else {
                            Text("保存主机")
                        }
                    }
                    .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                    .disabled(newHost.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || isSavingRemote)
                }
            }
            .onyxSheetSurface()
            .presentationDetents([.medium, .large])
            .interactiveDismissDisabled(isSavingRemote)
        }
    }

    private var isCurrentPromptSecret: Bool {
        let promptMsg = activeJob?.prompt?.message ?? ""
        return (activeJob?.prompt?.isSecret == true)
            || promptMsg.localizedCaseInsensitiveContains("password")
            || promptMsg.localizedCaseInsensitiveContains("passphrase")
            || promptMsg.localizedCaseInsensitiveContains("secret")
            || promptMsg.localizedCaseInsensitiveContains("token")
            || promptMsg.contains("密码")
            || promptMsg.contains("口令")
    }

    private func cancelActivePrompt() {
        pollTask?.cancel()
        pollTask = nil
        activeJob = nil
        promptInput = ""
        promptError = nil
        showPromptSecretPlaintext = false
        isSubmittingPrompt = false
    }

    private func isRemoteConnected(_ remote: RemoteHostDescriptor) -> Bool {
        if let rid = remote.remoteId, connectedIds.contains(rid) { return true }
        if let n = remote.name, connectedIds.contains(n) { return true }
        return false
    }

    @MainActor
    private func loadRemotes() async {
        guard let gw = gatewayURL else { return }
        isLoading = true
        defer { isLoading = false }
        if let resp = try? await APIClient.shared.fetchRemotes(baseURL: gw) {
            remotes = resp.remotes ?? []
            var set: Set<String> = []
            for c in resp.connected ?? [] {
                if let rid = c.remoteId, !rid.isEmpty { set.insert(rid) }
                if let n = c.name, !n.isEmpty { set.insert(n) }
            }
            connectedIds = set
        }
    }

    private func connect(_ remote: RemoteHostDescriptor) {
        guard let gw = gatewayURL else { return }
        feedbackError = nil
        let hop = remote.remoteMultiHop?.hops?.first
        let host = hop?.host ?? remote.name ?? ""
        let user = hop?.user ?? ""
        let port = hop?.port ?? 22
        Task { @MainActor in
            do {
                let job = try await APIClient.shared.connectRemote(
                    name: remote.displayName,
                    host: host,
                    user: user,
                    port: port,
                    baseURL: gw
                )
                activeJob = job
                startPollingJob(job.jobId)
            } catch {
                feedbackError = error.localizedDescription
            }
        }
    }

    @MainActor
    private func startPollingJob(_ jobId: String) {
        pollTask?.cancel()
        pollTask = Task {
            var consecutiveFailures = 0
            let maxConsecutiveFailures = 4
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 700_000_000)
                if Task.isCancelled { break }
                guard let gw = gatewayURL else {
                    activeJob = nil
                    break
                }
                do {
                    let job = try await APIClient.shared.fetchRemoteConnectStatus(jobId: jobId, baseURL: gw)
                    consecutiveFailures = 0
                    activeJob = job
                    if job.done == true {
                        if job.status == "error" {
                            feedbackError = job.error ?? String(localized: "SSH 连接失败")
                        } else {
                            await loadRemotes()
                            onConnectedChanged()
                        }
                        activeJob = nil
                        promptInput = ""
                        promptError = nil
                        showPromptSecretPlaintext = false
                        break
                    }
                } catch {
                    if isRequestCancellation(error) { break }
                    let isNotFound: Bool = {
                        if case APIError.serverError(let statusCode, _) = error, statusCode == 404 {
                            return true
                        }
                        return false
                    }()
                    consecutiveFailures += 1
                    if isNotFound || consecutiveFailures >= maxConsecutiveFailures {
                        activeJob = nil
                        promptInput = ""
                        promptError = nil
                        showPromptSecretPlaintext = false
                        isSubmittingPrompt = false
                        feedbackError = isNotFound
                            ? String(localized: "SSH 连接任务已失效或不存在，请重新连接")
                            : String(localized: "获取 SSH 连接状态失败：\(error.localizedDescription)")
                        break
                    }
                }
            }
            if !Task.isCancelled {
                pollTask = nil
            }
        }
    }

    private func submitPrompt() {
        guard let gw = gatewayURL, let job = activeJob, !isSubmittingPrompt else { return }
        let answer = isCurrentPromptSecret ? promptInput : promptInput.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !answer.isEmpty else {
            promptError = String(localized: "请输入认证信息")
            return
        }
        isSubmittingPrompt = true
        promptError = nil
        Task { @MainActor in
            defer { isSubmittingPrompt = false }
            do {
                try await APIClient.shared.respondToRemotePrompt(jobId: job.jobId, remoteId: job.remoteId, response: answer, baseURL: gw)
                promptInput = ""
                promptError = nil
                showPromptSecretPlaintext = false
                if let latest = try? await APIClient.shared.fetchRemoteConnectStatus(jobId: job.jobId, baseURL: gw) {
                    activeJob = latest
                }
            } catch {
                // 提交失败保留已有输入并在弹窗内显示错误提示，便于修正重试
                promptError = error.localizedDescription
            }
        }
    }

    private func disconnect(_ remote: RemoteHostDescriptor) {
        guard let gw = gatewayURL else { return }
        let rid = remote.remoteId ?? remote.name ?? ""
        guard !rid.isEmpty else { return }
        Task { @MainActor in
            do {
                try await APIClient.shared.disconnectRemote(remoteId: rid, baseURL: gw)
                await loadRemotes()
                onConnectedChanged()
            } catch {
                feedbackError = error.localizedDescription
            }
        }
    }

    private func saveNewRemote() {
        guard let gw = gatewayURL, !isSavingRemote else { return }
        let host = newHost.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !host.isEmpty else {
            addRemoteError = String(localized: "请输入主机地址")
            return
        }
        let name = newName.trimmingCharacters(in: .whitespacesAndNewlines)
        let user = newUser.trimmingCharacters(in: .whitespacesAndNewlines)
        let rawPort = newPort.trimmingCharacters(in: .whitespacesAndNewlines)
        let port: Int
        if rawPort.isEmpty {
            port = 22
        } else if let parsed = Int(rawPort), (1...65535).contains(parsed) {
            port = parsed
        } else {
            addRemoteError = String(localized: "端口必须为 1–65535 之间的整数")
            return
        }
        addRemoteError = nil
        isSavingRemote = true
        Task { @MainActor in
            defer { isSavingRemote = false }
            do {
                try await APIClient.shared.saveRemote(name: name.isEmpty ? host : name, host: host, user: user, port: port, baseURL: gw)
                newName = ""; newHost = ""; newUser = ""; newPort = "22"
                addRemoteError = nil
                showAddRemoteSheet = false
                await loadRemotes()
            } catch {
                addRemoteError = error.localizedDescription
            }
        }
    }
}
