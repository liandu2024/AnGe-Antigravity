import CoreImage
import PhotosUI
import SwiftUI
import UIKit

struct QRPhotoPickerSheet: UIViewControllerRepresentable {
    let onResult: (Result<String, QRPhotoDecodeError>) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(onResult: onResult)
    }

    func makeUIViewController(context: Context) -> PHPickerViewController {
        var config = PHPickerConfiguration(photoLibrary: .shared())
        config.filter = .images
        config.selectionLimit = 1
        let picker = PHPickerViewController(configuration: config)
        picker.delegate = context.coordinator
        return picker
    }

    func updateUIViewController(_ uiViewController: PHPickerViewController, context: Context) {}

    final class Coordinator: NSObject, PHPickerViewControllerDelegate {
        let onResult: (Result<String, QRPhotoDecodeError>) -> Void

        init(onResult: @escaping (Result<String, QRPhotoDecodeError>) -> Void) {
            self.onResult = onResult
        }

        func picker(_ picker: PHPickerViewController, didFinishPicking results: [PHPickerResult]) {
            picker.dismiss(animated: true)
            guard let provider = results.first?.itemProvider else {
                return
            }
            if provider.canLoadObject(ofClass: UIImage.self) {
                provider.loadObject(ofClass: UIImage.self) { [onResult] object, _ in
                    let decoded = (object as? UIImage).flatMap(Self.detectQRCode(in:))
                    Task { @MainActor in
                        if let decoded, !decoded.isEmpty {
                            let generator = UINotificationFeedbackGenerator()
                            generator.notificationOccurred(.success)
                            onResult(.success(decoded))
                        } else {
                            onResult(.failure(.noQRCodeFound))
                        }
                    }
                }
            } else {
                onResult(.failure(.noQRCodeFound))
            }
        }

        private nonisolated static func detectQRCode(in image: UIImage) -> String? {
            guard let ciImage = CIImage(image: image) ?? image.cgImage.map({ CIImage(cgImage: $0) }) else {
                return nil
            }
            let context = CIContext()
            let options: [String: Any] = [CIDetectorAccuracy: CIDetectorAccuracyHigh]
            guard let detector = CIDetector(ofType: CIDetectorTypeQRCode, context: context, options: options) else {
                return nil
            }
            let features = detector.features(in: ciImage)
            for feature in features {
                if let qr = feature as? CIQRCodeFeature,
                   let msg = qr.messageString?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !msg.isEmpty
                {
                    return msg
                }
            }
            return nil
        }
    }
}

enum QRPhotoDecodeError: LocalizedError, Sendable {
    case noQRCodeFound

    var errorDescription: String? {
        switch self {
        case .noQRCodeFound:
            return "未在图片中识别到有效配对二维码"
        }
    }
}
