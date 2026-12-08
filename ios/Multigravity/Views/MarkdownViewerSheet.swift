import SwiftUI
import PhotosUI
import AVFoundation
import CryptoKit

// MARK: - Markdown Viewer Sheet (Implementation Plan & Markdown Artifacts, Onyx v2 Editorial)
public struct MarkdownViewerSheet: View {
    @Environment(\.onyxRadii) private var radii
    @Environment(\.dismiss) private var dismiss
    public let data: MarkdownFileViewerData
    public let cascadeId: String?
    public let onDismiss: (() -> Void)?
    public let onProceed: (() -> Void)?
    public let onRetry: (() -> Void)?
    public let onRefresh: (() -> Void)?
    public let onOpenFile: ((String, String) -> Void)?

    @State private var previewImage: IdentifiableImage? = nil
    @State private var isShowingDocumentPicker: Bool = false
    @State private var toastSuccessMessage: String? = nil
    @State private var previewQuickLookURL: URL? = nil
    @State private var previewQuickLookTitle: String = ""
    @State private var artifactSnapshots: [ArtifactSnapshotItem] = []
    @State private var selectedSnapshot: ArtifactSnapshotItem? = nil
    @State private var showSnapshotsSheet: Bool = false
    @State private var showRawSource: Bool = false
    @State private var copiedContent: Bool = false

    public init(
        data: MarkdownFileViewerData,
        cascadeId: String? = nil,
        onDismiss: (() -> Void)? = nil,
        onProceed: (() -> Void)? = nil,
        onRetry: (() -> Void)? = nil,
        onRefresh: (() -> Void)? = nil,
        onOpenFile: ((String, String) -> Void)? = nil
    ) {
        self.data = data
        self.cascadeId = cascadeId
        self.onDismiss = onDismiss
        self.onProceed = onProceed
        self.onRetry = onRetry
        self.onRefresh = onRefresh
        self.onOpenFile = onOpenFile
    }

    private static let codeFenceLangByExt: [String: String] = [
        "go": "go", "js": "javascript", "mjs": "javascript", "cjs": "javascript",
        "ts": "typescript", "tsx": "tsx", "jsx": "jsx",
        "py": "python", "swift": "swift", "kt": "kotlin", "kts": "kotlin",
        "java": "java", "rs": "rust", "c": "c", "h": "c",
        "cpp": "cpp", "cc": "cpp", "hpp": "cpp", "cs": "csharp",
        "rb": "ruby", "php": "php", "css": "css", "scss": "scss", "less": "less",
        "json": "json", "yaml": "yaml", "yml": "yaml", "toml": "toml",
        "xml": "xml", "sql": "sql", "sh": "bash", "zsh": "bash", "bash": "bash",
        "r": "r", "rprofile": "r", "renviron": "r"
    ]

    private var activeRawText: String {
        selectedSnapshot?.content ?? data.content
    }

    private var fileExtension: String {
        let pathOnly = data.uri
            .split(separator: "#", maxSplits: 1).first
            .flatMap { $0.split(separator: "?", maxSplits: 1).first }
            .map(String.init) ?? data.uri
        let extFromURI = (pathOnly as NSString).pathExtension.lowercased()
        let extFromTitle = (data.title as NSString).pathExtension.lowercased()
        return !extFromURI.isEmpty ? extFromURI : extFromTitle
    }

    private var fileTypeBadge: String {
        switch fileExtension {
        case "", "md", "markdown": return "Markdown"
        case "swift": return "Swift"
        case "kt", "kts": return "Kotlin"
        case "ts", "tsx": return "TypeScript"
        case "js", "jsx", "mjs": return "JavaScript"
        case "go": return "Go"
        case "py": return "Python"
        case "json": return "JSON"
        case "yaml", "yml": return "YAML"
        default: return fileExtension.uppercased()
        }
    }

    private var compactSubtitlePath: String? {
        var raw = data.uri.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !raw.isEmpty else { return nil }
        if raw.hasPrefix("file://") {
            raw = URL(string: raw)?.path ?? String(raw.dropFirst("file://".count))
        }
        let parts = raw.split(separator: "/").map(String.init)
        if parts.count <= 3 { return raw }
        return parts.suffix(3).joined(separator: "/")
    }

    private var documentStatsText: String {
        let content = activeRawText
        guard !content.isEmpty else { return "" }
        let lineCount = max(1, content.components(separatedBy: .newlines).count)
        let bytes = Double(content.utf8.count)
        let sizeStr: String = bytes >= 1024.0
            ? String(format: "%.1f KB", bytes / 1024.0)
            : "\(Int(bytes)) B"
        return String(localized: "\(lineCount) 行 · \(sizeStr)")
    }

    private func formattedDisplayContent(_ raw: String) -> String {
        guard let lang = Self.codeFenceLangByExt[fileExtension] else { return raw }
        var fence = "```"
        while raw.contains(fence) { fence += "`" }
        return "\(fence)\(lang)\n\(raw)\n\(fence)"
    }

    private var shareURL: URL? {
        if let fileURL = data.cachedFileURL, FileManager.default.fileExists(atPath: fileURL.path) {
            return fileURL
        }
        guard !data.content.isEmpty else { return nil }
        let baseName = data.title.isEmpty ? "document" : data.title
        let safeName = baseName.replacingOccurrences(of: "/", with: "_")
        let fileName = safeName.hasSuffix(".md") ? safeName : "\(safeName).md"
        let uriKey = data.uri.isEmpty ? data.id : data.uri
        let digest = SHA256.hash(data: Data(uriKey.utf8))
        let hashPrefix = digest.compactMap { String(format: "%02x", $0) }.prefix(8).joined()
        let tempDir = FileManager.default.temporaryDirectory.appendingPathComponent("md-share-\(hashPrefix)", isDirectory: true)
        try? FileManager.default.createDirectory(at: tempDir, withIntermediateDirectories: true)
        let tempURL = tempDir.appendingPathComponent(fileName)
        try? data.content.write(to: tempURL, atomically: true, encoding: .utf8)
        return tempURL
    }

    public var body: some View {
        VStack(spacing: 0) {
            // 1. 顶栏（文档标题 + 路径副标题 + 复制按钮 + 完成胶囊）
            OnyxSheetHeader(
                title: data.title.isEmpty ? String(localized: "文档详情") : data.title,
                subtitle: compactSubtitlePath,
                subtitleMonospaced: true,
                onDismiss: {
                    onDismiss?()
                    dismiss()
                }
            ) {
                OnyxIconActionButton(
                    systemName: copiedContent ? "checkmark" : "doc.on.doc",
                    accessibilityLabel: String(localized: "复制全文"),
                    isDisabled: activeRawText.isEmpty
                ) {
                    UIPasteboard.general.string = activeRawText
                    UINotificationFeedbackGenerator().notificationOccurred(.success)
                    copiedContent = true
                    DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
                        copiedContent = false
                    }
                }
            }

            // 2. 紧凑元信息与快捷操作行
            if !data.isLoading && data.errorMessage == nil && !activeRawText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                HStack(spacing: 8) {
                    OnyxMonochromeBadge(fileTypeBadge, tone: .outlined)

                    if !documentStatsText.isEmpty {
                        Text(documentStatsText)
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .monospacedDigit()
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                    }

                    Spacer(minLength: 6)

                    if artifactSnapshots.count > 1 {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            showSnapshotsSheet = true
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: "clock.arrow.circlepath")
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                Text("历史 (\(artifactSnapshots.count))")
                            }
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: false))
                    }

                    if shareURL != nil {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            isShowingDocumentPicker = true
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: "folder")
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                Text("存储")
                            }
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: false))
                    }

                    if let url = shareURL {
                        ShareLink(item: url, preview: SharePreview(data.title.isEmpty ? String(localized: "文档详情") : data.title)) {
                            HStack(spacing: 4) {
                                Image(systemName: "square.and.arrow.up")
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                Text("分享")
                            }
                            .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .padding(.horizontal, 11)
                            .frame(minHeight: 30)
                            .background(radii.fieldShape.fill(OnyxTheme.surface))
                            .overlay(radii.fieldShape.stroke(OnyxTheme.outlineBorder, lineWidth: 0.85))
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 16)
                .padding(.bottom, 10)
                .background(OnyxTheme.shell)
            }

            OnyxHairlineDivider()

            // 3. 编辑级纯白正文流
            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 14) {
                    if data.isLoading {
                        VStack(spacing: 12) {
                            ProgressView()
                            Text("正在从电脑端拉取文档...")
                                .font(OnyxFont.sans(OnyxFont.base))
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                        .frame(maxWidth: .infinity, minHeight: 260)
                    } else if let err = data.errorMessage {
                        VStack(spacing: 14) {
                            Image(systemName: "exclamationmark.triangle")
                                .font(OnyxFont.sans(30, weight: .light))
                                .foregroundColor(OnyxTheme.warning)
                            Text(err)
                                .font(OnyxFont.sans(OnyxFont.base))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .multilineTextAlignment(.center)
                                .padding(.horizontal, 24)
                            if let retry = onRetry {
                                Button("重新加载", action: retry)
                                    .buttonStyle(OnyxPrimaryButtonStyle(compact: true, fullWidth: false))
                            }
                        }
                        .frame(maxWidth: .infinity, minHeight: 260)
                    } else if activeRawText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        VStack(spacing: 10) {
                            Image(systemName: "doc.text")
                                .font(OnyxFont.sans(30, weight: .light))
                                .foregroundColor(OnyxTheme.inkMuted)
                            Text("文档内容为空")
                                .font(OnyxFont.sans(OnyxFont.base))
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                        .frame(maxWidth: .infinity, minHeight: 220)
                    } else {
                        if let snap = selectedSnapshot {
                            OnyxGroupedCard(padding: 11, fillColor: OnyxTheme.frame) {
                                HStack(spacing: 8) {
                                    Image(systemName: "clock.arrow.circlepath")
                                        .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                    Text("正在预览历史版本 v\(snap.index)")
                                        .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                    Spacer()
                                    Button("返回最新") {
                                        selectedSnapshot = nil
                                    }
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                    .foregroundColor(OnyxTheme.primary)
                                }
                            }
                        }

                        if showRawSource {
                            ScrollView(.horizontal, showsIndicators: false) {
                                Text(activeRawText)
                                    .font(OnyxFont.mono(OnyxFont.sm))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .textSelection(.enabled)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                            }
                            .padding(14)
                            .background(
                                RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous)
                                    .fill(OnyxTheme.frame)
                            )
                            .overlay(
                                RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous)
                                    .stroke(OnyxTheme.border, lineWidth: 0.75)
                            )
                        } else {
                            MarkdownContentView(content: formattedDisplayContent(activeRawText), onImageTap: { url in
                                previewImage = IdentifiableImage(url: url)
                            })
                            .frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }
                }
                .padding(.horizontal, 18)
                .padding(.top, 16)
                .padding(.bottom, 32)
            }
            .background(OnyxTheme.surface)
            .modifier(DisableScrollEdgeEffectIfAvailable())
        }
        .safeAreaInset(edge: .bottom, spacing: 0) {
            if data.canProceed {
                OnyxBottomActionBar {
                    HStack(spacing: 10) {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.easeInOut(duration: 0.18)) {
                                showRawSource.toggle()
                            }
                        } label: {
                            Text(showRawSource ? String(localized: "返回排版") : String(localized: "查看源码"))
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(compact: false, fullWidth: false))

                        Button {
                            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                            onProceed?()
                        } label: {
                            Text("批准并继续执行")
                        }
                        .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                    }
                }
            }
        }
        .onyxSheetSurface()
        .task(id: data.uri) {
            guard let cid = cascadeId, !cid.isEmpty,
                  let gw = AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL else { return }
            if let list = try? await APIClient.shared.fetchArtifactSnapshots(
                cascadeId: cid,
                uri: data.uri,
                artifactName: data.title,
                baseURL: gw
            ), list.count > 1 {
                artifactSnapshots = list
            }
        }
        .sheet(isPresented: $showSnapshotsSheet) {
            ArtifactSnapshotsSheet(snapshots: artifactSnapshots) { snap in
                selectedSnapshot = snap
            }
        }
        .sheet(isPresented: $isShowingDocumentPicker) {
            if let url = shareURL {
                DocumentExporterRepresentable(url: url) { _ in
                    UINotificationFeedbackGenerator().notificationOccurred(.success)
                    toastSuccessMessage = String(localized: "已保存至“文件”")
                    DispatchQueue.main.asyncAfter(deadline: .now() + 2.6) {
                        toastSuccessMessage = nil
                    }
                }
            }
        }
        .overlay(alignment: .center) {
            if let msg = toastSuccessMessage {
                VStack(spacing: 10) {
                    Image(systemName: "checkmark.circle")
                        .font(OnyxFont.sans(32, weight: .medium))
                        .foregroundColor(OnyxTheme.success)
                    Text(msg)
                        .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .multilineTextAlignment(.center)
                }
                .padding(.horizontal, 24)
                .padding(.vertical, 18)
                .background(
                    RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous)
                        .fill(OnyxTheme.elevated)
                )
                .overlay(
                    RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous)
                        .stroke(OnyxTheme.cardEdge, lineWidth: 0.9)
                )
                .shadow(color: Color.black.opacity(0.14), radius: 16, x: 0, y: 6)
                .transition(.scale(scale: 0.9).combined(with: .opacity))
            }
        }
        .animation(.spring(response: 0.28, dampingFraction: 0.8), value: toastSuccessMessage)
        .fullScreenCover(item: $previewImage) { item in
            ImageViewerSheet(item: item)
                .presentationBackground(.clear)
                .ignoresSafeArea()
        }
        .environment(\.openURL, OpenURLAction { url in
            let clean = url.absoluteString.trimmingCharacters(in: .whitespacesAndNewlines)
            let unescaped = clean.removingPercentEncoding ?? clean
            let lower = unescaped.lowercased()
            let pathLower = url.path.lowercased()
            let uriParam = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems?.first(where: { $0.name == "uri" })?.value
            let decodedFileName: String = {
                if let param = uriParam, !param.isEmpty {
                    let fn = (param as NSString).lastPathComponent.removingPercentEncoding ?? (param as NSString).lastPathComponent
                    if !fn.isEmpty && fn != "raw" { return fn }
                }
                if let last = url.lastPathComponent.removingPercentEncoding, !last.isEmpty, last != "raw" {
                    return last
                }
                return (unescaped as NSString).lastPathComponent
            }()

            let videoExtensions = [".mp4", ".mov", ".m4v", ".webm", ".avi", ".mkv", ".3gp"]
            let isVideo = videoExtensions.contains { ext in
                lower.hasSuffix(ext) || pathLower.hasSuffix(ext) || (uriParam?.lowercased().hasSuffix(ext) ?? false)
            }
            if isVideo {
                previewQuickLookTitle = decodedFileName
                previewQuickLookURL = url
                return .handled
            }

            let imageExtensions = [".png", ".jpg", ".jpeg", ".webp", ".gif", ".heic", ".heif", ".bmp", ".svg", ".ico", ".tiff", ".tif"]
            let isImage = imageExtensions.contains { ext in
                lower.hasSuffix(ext) || pathLower.hasSuffix(ext) || (uriParam?.lowercased().hasSuffix(ext) ?? false)
            }
            if isImage {
                let resolved = APIClient.shared.resolveMediaURL(clean, baseURL: AppSettings.shared.serverURL ?? URL(string: "http://127.0.0.1:58900")!)
                if let imgURL = URL(string: resolved) {
                    previewImage = IdentifiableImage(url: imgURL)
                    return .handled
                }
            }
            if url.scheme?.lowercased() == "file"
                || lower.hasSuffix(".md") || lower.hasSuffix(".markdown")
                || pathLower.hasSuffix(".md") || pathLower.hasSuffix(".markdown")
                || lower.contains("/brain/") {
                if let onOpenFile {
                    onOpenFile(unescaped, decodedFileName)
                    return .handled
                }
            }
            return .systemAction
        })
        .sheet(isPresented: Binding(
            get: { previewQuickLookURL != nil },
            set: { if !$0 { previewQuickLookURL = nil } }
        )) {
            if let qlURL = previewQuickLookURL {
                QuickLookPreviewSheet(url: qlURL, title: previewQuickLookTitle) {
                    previewQuickLookURL = nil
                }
                .presentationDragIndicator(.visible)
            }
        }
    }
}
