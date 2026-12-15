import SwiftUI
import UIKit
import UserNotifications

@main
struct MultigravityApp: App {
    @UIApplicationDelegateAdaptor(AppQuickActionDelegate.self) private var appDelegate
    @StateObject private var store = GatewayStore()
    @State private var showHostManager = false
    @State private var showQRScanner = false

    var body: some Scene {
        WindowGroup {
            ContentView(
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

extension Notification.Name {
    static let agyQuickAction = Notification.Name("com.ghsaimo.antigravity.quickAction")
    static let agyOpenCascade = Notification.Name("com.ange.gravity.openCascade")
    static let agyAPNsTokenUpdated = Notification.Name("com.ange.gravity.apnsTokenUpdated")
}

@MainActor
final class PushNotificationHub {
    static let shared = PushNotificationHub()

    private(set) var latestAPNsToken: String?
    private(set) var pendingCascadeID: String?
    private var lastRegisteredKey: String?

    private init() {}

    var apnsEnvironment: String {
        if let url = Bundle.main.url(forResource: "embedded", withExtension: "mobileprovision"),
           let data = try? Data(contentsOf: url),
           let raw = String(data: data, encoding: .isoLatin1)
        {
            if raw.contains("<key>aps-environment</key>") {
                if let range = raw.range(of: "<key>aps-environment</key>") {
                    let tail = raw[range.upperBound...].prefix(120)
                    if tail.contains("production") {
                        return "production"
                    }
                    if tail.contains("development") {
                        return "sandbox"
                    }
                }
            }
        }
        #if DEBUG
        return "sandbox"
        #else
        return "production"
        #endif
    }

    func requestAuthorizationAndRegister() {
        let center = UNUserNotificationCenter.current()
        center.requestAuthorization(options: [.alert, .sound, .badge]) { granted, _ in
            guard granted else { return }
            DispatchQueue.main.async {
                UIApplication.shared.registerForRemoteNotifications()
            }
        }
    }

    func updateAPNsToken(_ hexToken: String) {
        let clean = hexToken.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !clean.isEmpty else { return }
        if latestAPNsToken != clean {
            latestAPNsToken = clean
            lastRegisteredKey = nil
        }
        NotificationCenter.default.post(name: .agyAPNsTokenUpdated, object: clean)
    }

    func enqueueOpenCascade(_ cascadeID: String) {
        let clean = cascadeID.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return }
        pendingCascadeID = clean
        NotificationCenter.default.post(name: .agyOpenCascade, object: clean)
    }

    func consumePendingCascadeID() -> String? {
        defer { pendingCascadeID = nil }
        return pendingCascadeID
    }

    func scheduleLocalNotification(title: String, body: String, kind: String, cascadeID: String) {
        let content = UNMutableNotificationContent()
        content.title = title.isEmpty ? "AnGe-Gravity" : title
        content.body = body.isEmpty ? "任务状态已更新" : body
        content.sound = .default
        if kind == "action" || kind == "error" {
            content.interruptionLevel = .timeSensitive
        } else {
            content.interruptionLevel = .active
        }
        if !cascadeID.isEmpty {
            content.threadIdentifier = "agy-\(cascadeID)"
            content.userInfo = ["cascade_id": cascadeID]
        }
        let identifier = cascadeID.isEmpty ? "agy-local-\(UUID().uuidString)" : "agy-local-\(cascadeID)"
        let request = UNNotificationRequest(identifier: identifier, content: content, trigger: nil)
        UNUserNotificationCenter.current().add(request, withCompletionHandler: nil)
    }

    func registerTokenWithGateway(pageURL: URL, cookies: [HTTPCookie]) {
        guard let token = latestAPNsToken, !token.isEmpty,
              let scheme = pageURL.scheme?.lowercased(),
              scheme == "http" || scheme == "https",
              let host = pageURL.host
        else {
            return
        }
        var comps = URLComponents()
        comps.scheme = scheme
        comps.host = host
        comps.port = pageURL.port
        comps.path = "/api/v1/device/push-token"
        guard let endpoint = comps.url else { return }

        let env = apnsEnvironment
        let dedupKey = "\(endpoint.absoluteString)|\(token)|\(env)"
        guard dedupKey != lastRegisteredKey else { return }

        let matchingCookies = cookies.filter { cookie in
            let domain = cookie.domain.trimmingCharacters(in: CharacterSet(charactersIn: ".")).lowercased()
            let lowerHost = host.lowercased()
            return lowerHost == domain || lowerHost.hasSuffix("." + domain)
        }
        guard !matchingCookies.isEmpty else { return }

        var request = URLRequest(url: endpoint, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 10)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        let cookieHeader = HTTPCookie.requestHeaderFields(with: matchingCookies)["Cookie"]
        if let cookieHeader, !cookieHeader.isEmpty {
            request.setValue(cookieHeader, forHTTPHeaderField: "Cookie")
        }

        let lang = Locale.preferredLanguages.first ?? "zh"
        let payload: [String: Any] = [
            "platform": "ios",
            "token_type": "alert",
            "token": token,
            "apns_env": env,
            "notifications_enabled": true,
            "live_activities_enabled": false,
            "lang": String(lang.prefix(12))
        ]
        guard let bodyData = try? JSONSerialization.data(withJSONObject: payload) else { return }
        request.httpBody = bodyData

        URLSession.shared.dataTask(with: request) { [weak self] _, response, error in
            guard error == nil, let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
                return
            }
            Task { @MainActor [weak self] in
                self?.lastRegisteredKey = dedupKey
            }
        }.resume()
    }
}

final class AppQuickActionDelegate: NSObject, UIApplicationDelegate, UNUserNotificationCenterDelegate {
    func application(
        _ application: UIApplication,
        didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil
    ) -> Bool {
        UNUserNotificationCenter.current().delegate = self
        Task { @MainActor in
            PushNotificationHub.shared.requestAuthorizationAndRegister()
        }
        return true
    }

    func application(
        _ application: UIApplication,
        didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data
    ) {
        let hex = deviceToken.map { String(format: "%02x", $0) }.joined()
        Task { @MainActor in
            PushNotificationHub.shared.updateAPNsToken(hex)
        }
    }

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

    // Show banners & play sound even while app is open in foreground
    nonisolated func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        willPresent notification: UNNotification,
        withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void
    ) {
        completionHandler([.banner, .sound, .list])
    }

    // Deep-link directly to the task conversation when tapping a lock-screen or banner notification
    nonisolated func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        didReceive response: UNNotificationResponse,
        withCompletionHandler completionHandler: @escaping () -> Void
    ) {
        let userInfo = response.notification.request.content.userInfo
        let cascadeID = (userInfo["cascade_id"] as? String) ?? ""
        if !cascadeID.isEmpty {
            Task { @MainActor in
                PushNotificationHub.shared.enqueueOpenCascade(cascadeID)
            }
        }
        completionHandler()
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
