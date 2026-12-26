import AVFoundation
import SwiftUI
import UIKit

struct QRScannerSheet: View {
    let onScanned: (String) -> Void
    @Environment(\.dismiss) private var dismiss

    @State private var isTorchOn = false
    @State private var torchAvailable = false
    @State private var statusMessage: String?
    @State private var toast: NativeTopToastItem?
    @State private var permissionDenied = false

    var body: some View {
        ZStack {
            Color.black.ignoresSafeArea()

            CameraQRScannerRepresentable(
                isTorchOn: $isTorchOn,
                torchAvailable: $torchAvailable,
                permissionDenied: $permissionDenied,
                statusMessage: $statusMessage,
                onScanned: { code in
                    let generator = UINotificationFeedbackGenerator()
                    generator.notificationOccurred(.success)
                    onScanned(code)
                    dismiss()
                }
            )
            .ignoresSafeArea()

            if permissionDenied || statusMessage != nil {
                fallbackView
            } else {
                scannerOverlay
            }
        }
        .onChange(of: statusMessage) { _, message in
            if let message { toast = NativeTopToastItem(message: message, isError: true) }
        }
        .overlay(alignment: .top) {
            NativeTopFloatingToastBanner(toast: toast, isDark: true, onDismiss: { toast = nil })
        }
        .animation(.spring(response: 0.28, dampingFraction: 0.86), value: toast)
    }

    private var scannerOverlay: some View {
        VStack(spacing: 0) {
            HStack {
                Button {
                    dismiss()
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundStyle(.white)
                        .frame(width: 40, height: 40)
                        .background(.black.opacity(0.45), in: Circle())
                        .overlay(Circle().stroke(.white.opacity(0.18), lineWidth: 1))
                }
                Spacer()
                if torchAvailable {
                    Button {
                        isTorchOn.toggle()
                    } label: {
                        Image(systemName: isTorchOn ? "flashlight.on.fill" : "flashlight.off.fill")
                            .font(.system(size: 16, weight: .medium))
                            .foregroundStyle(isTorchOn ? Color(red: 0.18, green: 0.83, blue: 0.75) : .white)
                            .frame(width: 40, height: 40)
                            .background(.black.opacity(0.45), in: Circle())
                            .overlay(Circle().stroke(.white.opacity(0.18), lineWidth: 1))
                    }
                }
            }
            .padding(.horizontal, 20)
            .padding(.top, 16)

            Spacer()

            ZStack {
                RoundedRectangle(cornerRadius: 20, style: .continuous)
                    .stroke(.white.opacity(0.85), lineWidth: 2)
                    .frame(width: 248, height: 248)
                RoundedRectangle(cornerRadius: 20, style: .continuous)
                    .stroke(Color(red: 0.06, green: 0.46, blue: 0.43).opacity(0.6), lineWidth: 6)
                    .frame(width: 248, height: 248)
                    .blur(radius: 4)
            }

            VStack(spacing: 6) {
                Text("扫描电脑端配对二维码")
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(.white)
                Text("在电脑终端运行 aggy pair，或在网关管理页展示二维码")
                    .font(.system(size: 13))
                    .foregroundStyle(.white.opacity(0.75))
                    .multilineTextAlignment(.center)
            }
            .padding(.horizontal, 28)
            .padding(.top, 24)

            Spacer()
        }
    }

    private var fallbackView: some View {
        VStack(spacing: 16) {
            Image(systemName: "camera.viewfinder")
                .font(.system(size: 36, weight: .light))
                .foregroundStyle(.white.opacity(0.85))
            HStack(spacing: 12) {
                Button("关闭") {
                    dismiss()
                }
                .padding(.horizontal, 18)
                .padding(.vertical, 10)
                .background(.white.opacity(0.14), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                .foregroundStyle(.white)

                if permissionDenied, let settingsURL = URL(string: UIApplication.openSettingsURLString) {
                    Button("前往系统设置") {
                        UIApplication.shared.open(settingsURL)
                    }
                    .padding(.horizontal, 18)
                    .padding(.vertical, 10)
                    .background(Color(red: 0.06, green: 0.46, blue: 0.43), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .foregroundStyle(.white)
                }
            }
        }
        .padding(24)
    }
}

private struct CameraQRScannerRepresentable: UIViewControllerRepresentable {
    @Binding var isTorchOn: Bool
    @Binding var torchAvailable: Bool
    @Binding var permissionDenied: Bool
    @Binding var statusMessage: String?
    let onScanned: (String) -> Void

    func makeUIViewController(context: Context) -> QRScannerViewController {
        let controller = QRScannerViewController()
        controller.onScanned = onScanned
        controller.onTorchAvailabilityChanged = { available in
            torchAvailable = available
        }
        controller.onError = { denied, message in
            permissionDenied = denied
            statusMessage = message
        }
        return controller
    }

    func updateUIViewController(_ uiViewController: QRScannerViewController, context: Context) {
        uiViewController.setTorch(enabled: isTorchOn)
    }
}

private nonisolated final class CaptureSessionRunner: @unchecked Sendable {
    let session = AVCaptureSession()
    private let queue = DispatchQueue(label: "com.ghsaimo.antigravity.qr-session")

    func startIfNeeded() {
        queue.async {
            if !self.session.isRunning {
                self.session.startRunning()
            }
        }
    }

    func stopIfNeeded() {
        queue.async {
            if self.session.isRunning {
                self.session.stopRunning()
            }
        }
    }
}

private final class QRScannerViewController: UIViewController, AVCaptureMetadataOutputObjectsDelegate {
    var onScanned: ((String) -> Void)?
    var onTorchAvailabilityChanged: ((Bool) -> Void)?
    var onError: ((Bool, String) -> Void)?

    private let sessionRunner = CaptureSessionRunner()
    private var previewLayer: AVCaptureVideoPreviewLayer?
    private var videoDevice: AVCaptureDevice?
    private var didEmitCode = false
    private var isConfigured = false

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black

        let preview = AVCaptureVideoPreviewLayer(session: sessionRunner.session)
        preview.videoGravity = .resizeAspectFill
        preview.frame = view.bounds
        view.layer.addSublayer(preview)
        previewLayer = preview

        checkPermissionAndConfigure()
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        previewLayer?.frame = view.bounds
    }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        didEmitCode = false
        if isConfigured {
            sessionRunner.startIfNeeded()
        }
    }

    override func viewWillDisappear(_ animated: Bool) {
        super.viewWillDisappear(animated)
        setTorch(enabled: false)
        sessionRunner.stopIfNeeded()
    }

    func setTorch(enabled: Bool) {
        guard let device = videoDevice, device.hasTorch else { return }
        do {
            try device.lockForConfiguration()
            device.torchMode = enabled ? .on : .off
            device.unlockForConfiguration()
        } catch {
            // Ignore hardware torch lock failures.
        }
    }

    private func checkPermissionAndConfigure() {
        switch AVCaptureDevice.authorizationStatus(for: .video) {
        case .authorized:
            configureSession()
        case .notDetermined:
            AVCaptureDevice.requestAccess(for: .video) { [weak self] granted in
                let copy = self
                Task { @MainActor in
                    guard let copy else { return }
                    if granted {
                        copy.configureSession()
                    } else {
                        copy.onError?(true, "需要相机权限以扫描电脑端配对二维码")
                    }
                }
            }
        case .denied, .restricted:
            onError?(true, "未开启相机权限，请在系统设置中允许访问相机")
        @unknown default:
            onError?(false, "当前设备不支持二维码扫描")
        }
    }

    private func configureSession() {
        guard !isConfigured else { return }
        guard let device = AVCaptureDevice.default(for: .video) else {
            onError?(false, "当前设备未检测到可用摄像头，请改为手动粘贴配对链接")
            return
        }
        videoDevice = device
        onTorchAvailabilityChanged?(device.hasTorch)

        do {
            let input = try AVCaptureDeviceInput(device: device)
            let metadataOutput = AVCaptureMetadataOutput()
            let session = sessionRunner.session
            session.beginConfiguration()
            if session.canAddInput(input) {
                session.addInput(input)
            }
            if session.canAddOutput(metadataOutput) {
                session.addOutput(metadataOutput)
                metadataOutput.setMetadataObjectsDelegate(self, queue: DispatchQueue.main)
                if metadataOutput.availableMetadataObjectTypes.contains(.qr) {
                    metadataOutput.metadataObjectTypes = [.qr]
                }
            }
            session.commitConfiguration()
            isConfigured = true

            sessionRunner.startIfNeeded()
        } catch {
            onError?(false, "初始化摄像头失败：\(error.localizedDescription)")
        }
    }

    nonisolated func metadataOutput(
        _ output: AVCaptureMetadataOutput,
        didOutput metadataObjects: [AVMetadataObject],
        from connection: AVCaptureConnection
    ) {
        guard let readable = metadataObjects.first as? AVMetadataMachineReadableCodeObject,
              let value = readable.stringValue,
              !value.isEmpty
        else {
            return
        }

        Task { @MainActor [weak self] in
            guard let self, !self.didEmitCode else { return }
            self.didEmitCode = true
            self.sessionRunner.stopIfNeeded()
            self.onScanned?(value)
        }
    }
}
