import SwiftUI
import UIKit

@main
struct MultigravityApp: App {
    @UIApplicationDelegateAdaptor(AppQuickActionDelegate.self) private var appDelegate
    @StateObject private var store = GatewayStore()
    @State private var showHostManager = false
    @State private var showQRScanner = false

    var body: some Scene {
        WindowGroup {
            SystemThemeBridgeView(
                store: store,
                showHostManager: $showHostManager,
                showQRScanner: $showQRScanner
            )
            .onOpenURL { url in
                _ = store.handleIncomingURL(url)
            }
            .onReceive(NotificationCenter.default.publisher(for: .agyQuickAction)) { note in
                guard let action = note.object as? String else { return }
                if action.hasSuffix(".scan-qr") {
                    showQRScanner = true
                } else if action.hasSuffix(".open-hosts") {
                    showHostManager = true
                }
            }
        }
    }
}

private struct SystemThemeBridgeView: View {
    @Environment(\.colorScheme) private var systemColorScheme
    @ObservedObject var store: GatewayStore
    @Binding var showHostManager: Bool
    @Binding var showQRScanner: Bool

    var body: some View {
        ContentView(
            store: store,
            systemColorScheme: systemColorScheme,
            showHostManager: $showHostManager,
            showQRScanner: $showQRScanner
        )
    }
}

extension Notification.Name {
    static let agyQuickAction = Notification.Name("com.ghsaimo.antigravity.quickAction")
}

final class AppQuickActionDelegate: NSObject, UIApplicationDelegate {
    func application(
        _ application: UIApplication,
        configurationForConnecting connectingSceneSession: UISceneSession,
        options: UIScene.ConnectionOptions
    ) -> UISceneConfiguration {
        if let shortcutItem = options.shortcutItem {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) {
                NotificationCenter.default.post(name: .agyQuickAction, object: shortcutItem.type)
            }
        }
        let config = UISceneConfiguration(name: nil, sessionRole: connectingSceneSession.role)
        config.delegateClass = QuickActionSceneDelegate.self
        return config
    }
}

final class QuickActionSceneDelegate: NSObject, UIWindowSceneDelegate {
    func windowScene(
        _ windowScene: UIWindowScene,
        performActionFor shortcutItem: UIApplicationShortcutItem,
        completionHandler: @escaping (Bool) -> Void
    ) {
        NotificationCenter.default.post(name: .agyQuickAction, object: shortcutItem.type)
        completionHandler(true)
    }
}
