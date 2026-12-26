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
            .onAppear {
                if let pending = PushNotificationHub.shared.pendingCascadeNavigation {
                    routeNotification(pending)
                }
            }
            .onReceive(NotificationCenter.default.publisher(for: .agyOpenCascade)) { note in
                if let nav = note.object as? PendingCascadeNavigation { routeNotification(nav) }
            }
        }
    }

    private func routeNotification(_ nav: PendingCascadeNavigation) {
        guard PushNotificationHub.shared.pendingCascadeNavigation == nav else { return }
        let hint = PushNotificationHub.shared.latestNotificationURLHint
        if !store.routeToGatewayForNotification(
            gatewayID: nav.gatewayId, gatewayURLHint: hint,
            cascadeID: nav.cascadeId, nodeID: nav.nodeId
        ) {
            PushNotificationHub.shared.cancelPendingCascade(attemptedEventId: nav.eventId)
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
    private(set) var latestNotificationURLHint: String?
    private var cascadeTracker = CascadeNavigationTracker()
    private var lastRegisteredKey: String?
    private var inFlightRegistrationKey: String?
    private var e2eeClockOffsetMs: Int64 = 0
    private var cachedWebAuthByOrigin: [String: GatewayWebAuthSnapshot] = [:]

    private init() {}

    var pendingCascadeNavigation: PendingCascadeNavigation? {
        cascadeTracker.pending
    }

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

    func enqueueOpenCascade(
        _ cascadeID: String,
        eventID: String? = nil,
        nodeID: String? = nil,
        gatewayID: String? = nil,
        gatewayURLHint: String? = nil
    ) {
        guard gatewayID?.isEmpty == false, nodeID?.isEmpty == false else { return }
        let cleanHint = gatewayURLHint?.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanEventID = eventID?.trimmingCharacters(in: .whitespacesAndNewlines)
        let resolvedEventID = (cleanEventID?.isEmpty == false) ? cleanEventID! : UUID().uuidString
        guard let nav = cascadeTracker.enqueue(
            cascadeId: cascadeID,
            eventId: resolvedEventID,
            nodeId: nodeID,
            gatewayId: gatewayID
        ) else {
            return
        }
        latestNotificationURLHint = (cleanHint?.isEmpty == false) ? cleanHint : nil
        NotificationCenter.default.post(name: .agyOpenCascade, object: nav)
    }

    func cancelPendingCascade(attemptedEventId: String? = nil) {
        cascadeTracker.cancelPending(attemptedEventId: attemptedEventId)
    }

    @discardableResult
    func acknowledgeOpenCascade(rawResult: Any?, attemptedEventId: String) -> Bool {
        cascadeTracker.acknowledge(rawResult: rawResult, attemptedEventId: attemptedEventId)
    }

    func scheduleLocalNotification(
        gatewayID: String, nodeID: String, eventID: String?,
        title: String, body: String, kind: String, cascadeID: String
    ) {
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
            content.threadIdentifier = "agy-\(gatewayID)-\(nodeID)-\(cascadeID)"
            content.userInfo = [
                "cascade_id": cascadeID, "gateway_id": gatewayID, "node_id": nodeID,
                "event_id": eventID?.isEmpty == false ? eventID! : UUID().uuidString
            ]
        }
        let identifier = cascadeID.isEmpty ? "agy-local-\(UUID().uuidString)" : content.threadIdentifier
        let request = UNNotificationRequest(identifier: identifier, content: content, trigger: nil)
        UNUserNotificationCenter.current().add(request, withCompletionHandler: nil)
    }

    private func originKey(for url: URL) -> String? {
        guard let scheme = url.scheme?.lowercased(),
              (scheme == "http" || scheme == "https"),
              let host = PairingLinkParser.normalizeHostKey(url.host)
        else {
            return nil
        }
        let port = url.port ?? (scheme == "https" ? 443 : 80)
        return "\(scheme)://\(host):\(port)"
    }

    func registerTokenWithGateway(
        pageURL: URL,
        cookies: [HTTPCookie],
        webAuth: GatewayWebAuthSnapshot? = nil
    ) {
        guard let token = latestAPNsToken, !token.isEmpty,
              let scheme = pageURL.scheme?.lowercased(),
              scheme == "http" || scheme == "https",
              let host = pageURL.host,
              let origKey = originKey(for: pageURL)
        else {
            return
        }

        if let webAuth,
           (webAuth.e2eeDeviceID != nil || webAuth.bearerToken != nil)
        {
            cachedWebAuthByOrigin[origKey] = webAuth
        }
        let effectiveWebAuth = webAuth ?? cachedWebAuthByOrigin[origKey]

        var comps = URLComponents()
        comps.scheme = scheme
        comps.host = host
        comps.port = pageURL.port
        comps.path = "/api/v1/device/push-token"
        guard let endpoint = comps.url else { return }

        let env = apnsEnvironment
        let devTag = effectiveWebAuth?.e2eeDeviceID ?? "cookie"
        let dedupKey = "\(endpoint.absoluteString)|\(devTag)|\(token)|\(env)"
        guard dedupKey != lastRegisteredKey, dedupKey != inFlightRegistrationKey else { return }

        let lang = Locale.preferredLanguages.first ?? "zh"
        sendPushRegistrationAttempt(
            pageURL: pageURL,
            token: token,
            apnsEnv: env,
            lang: lang,
            cookies: cookies,
            webAuth: effectiveWebAuth,
            dedupKey: dedupKey,
            forceEncrypted: false,
            retriedClockSkew: false
        )
    }

    private func sendPushRegistrationAttempt(
        pageURL: URL,
        token: String,
        apnsEnv: String,
        lang: String,
        cookies: [HTTPCookie],
        webAuth: GatewayWebAuthSnapshot?,
        dedupKey: String,
        forceEncrypted: Bool,
        retriedClockSkew: Bool
    ) {
        guard let prepared = GatewayPushRegistrationBuilder.buildRequest(
            pageURL: pageURL,
            token: token,
            apnsEnv: apnsEnv,
            lang: lang,
            cookies: cookies,
            webAuth: webAuth,
            forceEncrypted: forceEncrypted,
            clockOffsetMs: e2eeClockOffsetMs
        ) else {
            return
        }

        inFlightRegistrationKey = dedupKey
        URLSession.shared.dataTask(with: prepared.urlRequest) { [weak self] data, response, error in
            let outcome = GatewayPushRegistrationBuilder.verifyResponse(
                data: data,
                response: response,
                error: error,
                transport: prepared.transport
            )
            Task { @MainActor [weak self] in
                guard let self else { return }
                if self.inFlightRegistrationKey == dedupKey {
                    self.inFlightRegistrationKey = nil
                }
                switch outcome {
                case .succeeded:
                    self.lastRegisteredKey = dedupKey
                case .retryEncrypted:
                    if !forceEncrypted, webAuth?.e2eeDeviceID != nil, webAuth?.e2eeKeyB64 != nil {
                        self.sendPushRegistrationAttempt(
                            pageURL: pageURL,
                            token: token,
                            apnsEnv: apnsEnv,
                            lang: lang,
                            cookies: cookies,
                            webAuth: webAuth,
                            dedupKey: dedupKey,
                            forceEncrypted: true,
                            retriedClockSkew: retriedClockSkew
                        )
                    }
                case .retryClockSkew(let serverTsMs):
                    if !retriedClockSkew {
                        let localNowMs = Int64(Date().timeIntervalSince1970 * 1000)
                        self.e2eeClockOffsetMs = serverTsMs - localNowMs
                        self.sendPushRegistrationAttempt(
                            pageURL: pageURL,
                            token: token,
                            apnsEnv: apnsEnv,
                            lang: lang,
                            cookies: cookies,
                            webAuth: webAuth,
                            dedupKey: dedupKey,
                            forceEncrypted: forceEncrypted,
                            retriedClockSkew: true
                        )
                    }
                case .failed:
                    break
                }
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
        if let nav = PendingCascadeNavigation.fromNotification(
            userInfo, fallbackEventID: response.notification.request.identifier
        ) {
            let hint = userInfo["url"] as? String
            Task { @MainActor in
                PushNotificationHub.shared.enqueueOpenCascade(
                    nav.cascadeId, eventID: nav.eventId, nodeID: nav.nodeId,
                    gatewayID: nav.gatewayId, gatewayURLHint: hint
                )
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
