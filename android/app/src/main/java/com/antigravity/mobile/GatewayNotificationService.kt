package com.antigravity.mobile

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.webkit.CookieManager
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import com.antigravity.mobile.data.GatewayStore
import com.antigravity.mobile.data.PairingLinkParser
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.json.JSONObject
import java.net.URI
import java.security.SecureRandom
import java.security.cert.X509Certificate
import java.util.UUID
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLContext
import javax.net.ssl.TrustManager
import javax.net.ssl.X509TrustManager

interface ManagedEventSocket {
    fun close(code: Int, reason: String?)
    fun cancel()
}

interface ManagedSocketListener {
    fun onOpen()
    fun onMessage(text: String)
    fun onClosed(code: Int, reason: String)
    fun onFailure(httpCode: Int?)
}

interface ReconnectScheduler {
    fun schedule(delayMs: Long, task: () -> Unit)
    fun cancelAll()
}

interface PersistedUrlStore {
    fun getLastUrl(): String?
    fun setLastUrl(url: String?)
}

enum class BackgroundEventsConnectAction {
    CONNECT,
    SUSPEND_PURE_RELAY,
    SUSPEND_MISSING_PUBLIC_COOKIE,
    SUSPEND_AUTH_REJECTED
}

enum class BackgroundChannelCapability {
    FOREGROUND_WS_SUPPORTED,
    UNSUPPORTED_PURE_RELAY_E2EE_ONLY,
    REQUIRES_WEB_SESSION_COOKIE,
    BLOCKED_AUTH_TERMINAL,
    BLOCKED_UPGRADE_REQUIRED
}

// NotificationManager uses (tag, id). PendingIntent ignores extras when matching.
// Use the same unambiguous route in both keys, including for Java hash collisions.
internal fun taskNotificationKey(gateway: String, node: String, cascade: String): String {
    if (cascade.isEmpty()) return "event-${UUID.randomUUID()}"
    return "task-${gateway.length}:$gateway${node.length}:$node$cascade"
}

object BackgroundEventsPolicy {
    private const val MAX_TERMINAL_CACHE_ENTRIES = 128
    // Keep this allowlist aligned with internal/auth.DeviceCookieName.
    private const val DEVICE_COOKIE = "agy_dt"
    private val terminalLock = Any()
    private val sharedRelay426Origins = LinkedHashSet<String>()
    private val sharedAuthRejectedCookieByOrigin = LinkedHashMap<String, String>()

    private fun normalizeOriginKey(origin: String?): String {
        return origin?.trim()?.lowercase().orEmpty()
    }

    fun extractAuthCookieFingerprint(rawCookie: String?): String {
        val raw = rawCookie?.trim().orEmpty()
        if (raw.isEmpty()) return ""
        val pairs = mutableListOf<String>()
        for (segment in raw.split(';')) {
            val trimmed = segment.trim()
            if (trimmed.isEmpty()) continue
            val eqIdx = trimmed.indexOf('=')
            if (eqIdx <= 0) continue
            val key = trimmed.substring(0, eqIdx).trim()
            val value = trimmed.substring(eqIdx + 1).trim()
            if (key.isEmpty() || value.isEmpty()) continue
            if (key != DEVICE_COOKIE) continue
            pairs.add("$key=$value")
        }
        if (pairs.isEmpty()) return ""
        pairs.sort()
        return pairs.joinToString("; ")
    }

    fun isPureRelayHost(rawHost: String?): Boolean {
        val host = PairingLinkParser.normalizeHostKey(rawHost) ?: return false
        if (PairingLinkParser.isPrivateOrLocalHost(host)) return false
        val firstLabel = host.substringBefore('.')
        return firstLabel.startsWith("r-") && firstLabel.length > 2
    }

    fun recordRelay426Origin(origin: String) {
        val norm = normalizeOriginKey(origin)
        if (norm.isEmpty()) return
        synchronized(terminalLock) {
            sharedRelay426Origins.remove(norm)
            sharedRelay426Origins.add(norm)
            while (sharedRelay426Origins.size > MAX_TERMINAL_CACHE_ENTRIES) {
                val oldest = sharedRelay426Origins.iterator().next()
                sharedRelay426Origins.remove(oldest)
            }
        }
    }

    fun isRelay426Origin(origin: String): Boolean {
        val norm = normalizeOriginKey(origin)
        if (norm.isEmpty()) return false
        return synchronized(terminalLock) { norm in sharedRelay426Origins }
    }

    fun recordAuthRejectedCookie(origin: String, cookie: String) {
        val norm = normalizeOriginKey(origin)
        if (norm.isEmpty()) return
        val authFp = extractAuthCookieFingerprint(cookie)
        synchronized(terminalLock) {
            sharedAuthRejectedCookieByOrigin.remove(norm)
            sharedAuthRejectedCookieByOrigin[norm] = authFp
            while (sharedAuthRejectedCookieByOrigin.size > MAX_TERMINAL_CACHE_ENTRIES) {
                val oldestKey = sharedAuthRejectedCookieByOrigin.keys.iterator().next()
                sharedAuthRejectedCookieByOrigin.remove(oldestKey)
            }
        }
    }

    fun resolveAuthRejectedCookie(origin: String, currentCookie: String): String? {
        val norm = normalizeOriginKey(origin)
        if (norm.isEmpty()) return null
        val authFp = extractAuthCookieFingerprint(currentCookie)
        synchronized(terminalLock) {
            val prev = sharedAuthRejectedCookieByOrigin[norm] ?: return null
            if (prev != authFp) {
                sharedAuthRejectedCookieByOrigin.remove(norm)
                return null
            }
            return prev
        }
    }

    fun clearAuthRejectedCookie(origin: String) {
        val norm = normalizeOriginKey(origin)
        if (norm.isEmpty()) return
        synchronized(terminalLock) {
            sharedAuthRejectedCookieByOrigin.remove(norm)
        }
    }

    fun clearTerminalOrigin(origin: String) {
        val norm = normalizeOriginKey(origin)
        if (norm.isEmpty()) return
        synchronized(terminalLock) {
            sharedRelay426Origins.remove(norm)
            sharedAuthRejectedCookieByOrigin.remove(norm)
        }
    }

    fun clearAllTerminalStates() {
        synchronized(terminalLock) {
            sharedRelay426Origins.clear()
            sharedAuthRejectedCookieByOrigin.clear()
        }
    }

    fun isBlockedByTerminalState(host: String, origin: String, cookie: String?): Boolean {
        if (isPureRelayHost(host) || isRelay426Origin(origin)) return true
        val cleanCookie = cookie?.trim().orEmpty()
        return resolveAuthRejectedCookie(origin, cleanCookie) != null
    }

    fun describeCapability(
        distributionChannel: String,
        host: String,
        origin: String,
        cookie: String?
    ): BackgroundChannelCapability {
        if (isPureRelayHost(host)) {
            return BackgroundChannelCapability.UNSUPPORTED_PURE_RELAY_E2EE_ONLY
        }
        if (isRelay426Origin(origin)) {
            return BackgroundChannelCapability.BLOCKED_UPGRADE_REQUIRED
        }
        val cleanCookie = cookie?.trim().orEmpty()
        val authFp = extractAuthCookieFingerprint(cleanCookie)
        val isLocal = PairingLinkParser.isPrivateOrLocalHost(host)
        if (!isLocal && authFp.isEmpty()) {
            return BackgroundChannelCapability.REQUIRES_WEB_SESSION_COOKIE
        }
        if (resolveAuthRejectedCookie(origin, cleanCookie) != null) {
            return BackgroundChannelCapability.BLOCKED_AUTH_TERMINAL
        }
        // Both "direct" and "play" builds use the direct foreground WebSocket channel when reachable.
        return if (distributionChannel.isNotEmpty()) {
            BackgroundChannelCapability.FOREGROUND_WS_SUPPORTED
        } else {
            BackgroundChannelCapability.FOREGROUND_WS_SUPPORTED
        }
    }

    fun decide(
        host: String,
        origin: String,
        cookie: String?,
        relay426Origins: Set<String> = emptySet(),
        rejectedCookieForOrigin: String? = null
    ): BackgroundEventsConnectAction {
        val normOrigin = normalizeOriginKey(origin)
        if (isPureRelayHost(host) || normOrigin in relay426Origins || isRelay426Origin(normOrigin)) {
            return BackgroundEventsConnectAction.SUSPEND_PURE_RELAY
        }
        val cleanCookie = cookie?.trim().orEmpty()
        val authFp = extractAuthCookieFingerprint(cleanCookie)
        val isLocal = PairingLinkParser.isPrivateOrLocalHost(host)
        if (!isLocal && authFp.isEmpty()) {
            return BackgroundEventsConnectAction.SUSPEND_MISSING_PUBLIC_COOKIE
        }
        val effectiveRejected = rejectedCookieForOrigin?.let { extractAuthCookieFingerprint(it).ifEmpty { it } }
            ?: resolveAuthRejectedCookie(normOrigin, cleanCookie)
        if (effectiveRejected != null && effectiveRejected == authFp) {
            return BackgroundEventsConnectAction.SUSPEND_AUTH_REJECTED
        }
        return BackgroundEventsConnectAction.CONNECT
    }

    fun shouldScheduleReconnectAfterFailure(httpStatusCode: Int?): Boolean {
        if (httpStatusCode == null) return true
        return httpStatusCode != 426 && httpStatusCode != 401 && httpStatusCode != 403
    }
}

class NotificationServiceController(
    private val urlStore: PersistedUrlStore,
    private val cookieProvider: (origin: String) -> String?,
    private val socketConnector: (
        wsUrl: String,
        origin: String,
        cookie: String?,
        host: String,
        listener: ManagedSocketListener
    ) -> ManagedEventSocket,
    private val scheduler: ReconnectScheduler,
    private val hasConfiguredProfiles: () -> Boolean = { true },
    private val onStartForeground: () -> Unit = {},
    private val onStopService: () -> Unit = {},
    private val onAlertFrame: (origin: String, frame: String) -> Unit = { _, _ -> },
    private val isAllowedEndpoint: (origin: String) -> Boolean = { true }
) {
    private val lock = Any()
    private val schemeSep = ":" + "//"

    var connGeneration: Long = 0L
        private set
    var currentBaseUrl: String? = null
        private set
    var currentOrigin: String? = null
        private set
    var isStopped: Boolean = false
        private set
    var lastConnectAction: BackgroundEventsConnectAction? = null
        private set

    private var activeSocket: ManagedEventSocket? = null
    private var reconnectDelayMs: Long = 3_000L
    private val relay426Origins = HashSet<String>()
    private val authRejectedCookieByOrigin = HashMap<String, String>()

    private data class EndpointTarget(
        val bareHost: String,
        val origin: String,
        val wsUrl: String
    )

    private fun parseEndpointTarget(rawUrl: String?): EndpointTarget? {
        val trimmed = rawUrl?.trim()?.takeIf { it.isNotEmpty() } ?: return null
        val parsed = runCatching { URI(trimmed) }.getOrNull() ?: return null
        val scheme = parsed.scheme?.lowercase() ?: return null
        if (scheme != "http" && scheme != "https") return null
        val rawHost = parsed.host?.takeIf { it.isNotBlank() } ?: return null
        val bareHost = rawHost.trim('[', ']')
        if (bareHost.isEmpty()) return null
        val wireHost = if (bareHost.contains(':')) "[$bareHost]" else bareHost
        val wsScheme = if (scheme == "https") "wss" else "ws"
        val isDefaultPort =
            (scheme == "https" && parsed.port == 443) || (scheme == "http" && parsed.port == 80)
        val portPart = if (parsed.port > 0 && !isDefaultPort) ":${parsed.port}" else ""
        val origin = "$scheme$schemeSep$wireHost$portPart"
        val wsUrl = "$wsScheme$schemeSep$wireHost$portPart/gateway/events"
        return EndpointTarget(bareHost = bareHost, origin = origin, wsUrl = wsUrl)
    }

    fun onStartCommand(action: String?, explicitBaseUrl: String?): Int {
        var shouldStartFg = false
        var shouldStopSvc = false
        synchronized(lock) {
            if (action == GatewayNotificationService.ACTION_STOP) {
                stopLocked(clearPersistedUrl = true)
                shouldStopSvc = true
            } else if (!hasConfiguredProfiles()) {
                // M05: All hosts deleted — reject even an explicit late baseUrl without persisting or dialing.
                stopLocked(clearPersistedUrl = true)
                shouldStopSvc = true
            } else {
                val priorPersistedUrl = urlStore.getLastUrl()?.trim()?.takeIf { it.isNotEmpty() }
                val priorPersistedTarget = parseEndpointTarget(priorPersistedUrl)
                val cleanExplicit = explicitBaseUrl?.trim()?.takeIf { it.isNotEmpty() }
                val explicitTarget = parseEndpointTarget(cleanExplicit)
                if (cleanExplicit != null && (explicitTarget == null || !isAllowedEndpoint(explicitTarget.origin))) {
                    // M05: Explicit URL is malformed or belongs to a removed host while other hosts remain.
                    val curOrig = currentOrigin
                    if (activeSocket != null && curOrig != null && isAllowedEndpoint(curOrig)) {
                        return@synchronized
                    }
                    if (priorPersistedUrl != null && priorPersistedTarget != null && isAllowedEndpoint(priorPersistedTarget.origin)) {
                        isStopped = false
                        currentBaseUrl = priorPersistedUrl
                        currentOrigin = priorPersistedTarget.origin
                        reconnectDelayMs = 3_000L
                        connectOrSuspendLocked(priorPersistedTarget)
                        if (lastConnectAction == BackgroundEventsConnectAction.CONNECT && activeSocket != null) {
                            shouldStartFg = true
                        } else {
                            suspendIdleLocked()
                            shouldStopSvc = true
                        }
                    } else {
                        stopLocked(clearPersistedUrl = true)
                        shouldStopSvc = true
                    }
                } else {
                    val candidateUrl = cleanExplicit ?: priorPersistedUrl
                    val target = explicitTarget ?: priorPersistedTarget
                    if (candidateUrl == null || target == null || !isAllowedEndpoint(target.origin)) {
                        stopLocked(clearPersistedUrl = true)
                        shouldStopSvc = true
                    } else {
                        if (currentOrigin == null && priorPersistedTarget == null) {
                            // Fresh profile/urlStore lifecycle (no persisted URL): clear stale process-wide terminal cache
                            // for this origin, while preserving terminal 401/426 across Service destroy/recreate when
                            // persisted lastUrl still points to the same profile origin.
                            BackgroundEventsPolicy.clearTerminalOrigin(target.origin)
                        }
                        isStopped = false
                        urlStore.setLastUrl(target.origin)
                        val originChanged = !target.origin.equals(currentOrigin, ignoreCase = true)
                        currentBaseUrl = candidateUrl
                        if (originChanged || activeSocket == null) {
                            currentOrigin = target.origin
                            reconnectDelayMs = 3_000L
                            connectOrSuspendLocked(target)
                        }
                        if (lastConnectAction == BackgroundEventsConnectAction.CONNECT && activeSocket != null) {
                            shouldStartFg = true
                        } else {
                            // M06: Suspended (pure relay, missing cookie, or auth rejected) — never promote
                            // or keep an idle foreground service running with zero active connections.
                            suspendIdleLocked()
                            shouldStopSvc = true
                        }
                    }
                }
            }
        }
        if (shouldStopSvc) {
            onStopService()
            return Service.START_NOT_STICKY
        }
        if (shouldStartFg) {
            onStartForeground()
        }
        return Service.START_STICKY
    }

    fun onStopRequested() {
        synchronized(lock) {
            stopLocked(clearPersistedUrl = true)
        }
        onStopService()
    }

    fun onForegroundTimeout() {
        synchronized(lock) {
            stopLocked(clearPersistedUrl = false)
        }
        onStopService()
    }

    fun onDestroy(clearPersistedUrl: Boolean = false) {
        synchronized(lock) {
            stopLocked(clearPersistedUrl = clearPersistedUrl)
        }
    }

    private fun suspendIdleLocked() {
        reconnectDelayMs = 3_000L
        scheduler.cancelAll()
        val old = activeSocket
        activeSocket = null
        runCatching { old?.cancel() }
        runCatching { old?.close(1000, "service suspended") }
    }

    private fun stopLocked(clearPersistedUrl: Boolean) {
        val prevOrigin = currentOrigin ?: parseEndpointTarget(urlStore.getLastUrl())?.origin
        connGeneration += 1L
        isStopped = true
        currentBaseUrl = null
        currentOrigin = null
        lastConnectAction = null
        reconnectDelayMs = 3_000L
        scheduler.cancelAll()
        if (clearPersistedUrl) {
            urlStore.setLastUrl(null)
            if (prevOrigin != null) {
                BackgroundEventsPolicy.clearTerminalOrigin(prevOrigin)
            }
        }
        val old = activeSocket
        activeSocket = null
        runCatching { old?.cancel() }
        runCatching { old?.close(1000, "service stopped") }
    }

    private fun connectOrSuspendLocked(explicitTarget: EndpointTarget? = null) {
        connGeneration += 1L
        val myGen = connGeneration
        scheduler.cancelAll()
        val prev = activeSocket
        activeSocket = null
        runCatching { prev?.cancel() }

        if (isStopped) return
        val target = explicitTarget ?: parseEndpointTarget(currentBaseUrl) ?: return
        if (!hasConfiguredProfiles() || !isAllowedEndpoint(target.origin)) {
            return
        }
        currentOrigin = target.origin
        val normOrigin = target.origin.lowercase()

        val cookie = runCatching { cookieProvider(target.origin) }.getOrNull()?.trim().orEmpty()
        val authFp = BackgroundEventsPolicy.extractAuthCookieFingerprint(cookie)
        val prevRejected = authRejectedCookieByOrigin[normOrigin]
        if (prevRejected != null && prevRejected != authFp) {
            authRejectedCookieByOrigin.remove(normOrigin)
        }
        val sharedRejected = BackgroundEventsPolicy.resolveAuthRejectedCookie(normOrigin, cookie)

        val action = BackgroundEventsPolicy.decide(
            host = target.bareHost,
            origin = target.origin,
            cookie = cookie,
            relay426Origins = relay426Origins,
            rejectedCookieForOrigin = authRejectedCookieByOrigin[normOrigin] ?: sharedRejected
        )
        lastConnectAction = action
        if (action != BackgroundEventsConnectAction.CONNECT) {
            return
        }

        var socketRef: ManagedEventSocket? = null
        val listener = object : ManagedSocketListener {
            override fun onOpen() {
                synchronized(lock) {
                    if (isStopped || myGen != connGeneration) return
                    if (activeSocket != null && socketRef != null && activeSocket !== socketRef) return
                    reconnectDelayMs = 3_000L
                    authRejectedCookieByOrigin.remove(normOrigin)
                    BackgroundEventsPolicy.clearAuthRejectedCookie(normOrigin)
                }
            }

            override fun onMessage(text: String) {
                val allowed = synchronized(lock) {
                    !isStopped &&
                        myGen == connGeneration &&
                        (activeSocket == null || socketRef == null || activeSocket === socketRef)
                }
                if (allowed) {
                    onAlertFrame(target.origin, text)
                }
            }

            override fun onClosed(code: Int, reason: String) {
                synchronized(lock) {
                    if (isStopped || myGen != connGeneration) return
                    if (activeSocket != null && socketRef != null && activeSocket !== socketRef) return
                    activeSocket = null
                    scheduleReconnectLocked(myGen)
                }
            }

            override fun onFailure(httpCode: Int?) {
                var shouldStopOnSuspend = false
                synchronized(lock) {
                    if (isStopped || myGen != connGeneration) return
                    if (activeSocket != null && socketRef != null && activeSocket !== socketRef) return
                    activeSocket = null
                    if (httpCode == 426) {
                        relay426Origins.add(normOrigin)
                        BackgroundEventsPolicy.recordRelay426Origin(normOrigin)
                        lastConnectAction = BackgroundEventsConnectAction.SUSPEND_PURE_RELAY
                        suspendIdleLocked()
                        shouldStopOnSuspend = true
                    } else if (httpCode == 401 || httpCode == 403) {
                        authRejectedCookieByOrigin[normOrigin] = authFp
                        BackgroundEventsPolicy.recordAuthRejectedCookie(normOrigin, cookie)
                        lastConnectAction = BackgroundEventsConnectAction.SUSPEND_AUTH_REJECTED
                        suspendIdleLocked()
                        shouldStopOnSuspend = true
                    } else if (BackgroundEventsPolicy.shouldScheduleReconnectAfterFailure(httpCode)) {
                        scheduleReconnectLocked(myGen)
                    }
                }
                if (shouldStopOnSuspend) {
                    onStopService()
                }
            }
        }

        val created = socketConnector(
            target.wsUrl,
            target.origin,
            cookie.ifEmpty { null },
            target.bareHost,
            listener
        )
        socketRef = created
        if (isStopped || myGen != connGeneration) {
            runCatching { created.cancel() }
            return
        }
        activeSocket = created
    }

    private fun scheduleReconnectLocked(expectedGen: Long) {
        if (isStopped || expectedGen != connGeneration) return
        val delay = reconnectDelayMs
        reconnectDelayMs = (reconnectDelayMs * 2).coerceAtMost(25_000L)
        scheduler.cancelAll()
        scheduler.schedule(delay) {
            var shouldStopSvc = false
            synchronized(lock) {
                if (isStopped || expectedGen != connGeneration) return@synchronized
                val target = parseEndpointTarget(currentBaseUrl)
                if (!hasConfiguredProfiles() || target == null || !isAllowedEndpoint(target.origin)) {
                    stopLocked(clearPersistedUrl = true)
                    shouldStopSvc = true
                    return@synchronized
                }
                connectOrSuspendLocked(target)
                if (lastConnectAction != BackgroundEventsConnectAction.CONNECT || activeSocket == null) {
                    suspendIdleLocked()
                    shouldStopSvc = true
                }
            }
            if (shouldStopSvc) {
                onStopService()
            }
        }
    }
}

class GatewayNotificationService : Service() {

    private val handler = Handler(Looper.getMainLooper())
    private var pendingRunnable: Runnable? = null
    private var isInForeground = false
    private lateinit var controller: NotificationServiceController

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        ensureChannels(this)
        controller = NotificationServiceController(
            urlStore = object : PersistedUrlStore {
                override fun getLastUrl(): String? {
                    return getSharedPreferences(PREFS_NAME, MODE_PRIVATE).getString(KEY_LAST_URL, null)
                }

                override fun setLastUrl(url: String?) {
                    val editor = getSharedPreferences(PREFS_NAME, MODE_PRIVATE).edit()
                    if (url.isNullOrBlank()) {
                        editor.remove(KEY_LAST_URL)
                    } else {
                        editor.putString(KEY_LAST_URL, url)
                    }
                    editor.apply()
                }
            },
            cookieProvider = { origin ->
                runCatching { CookieManager.getInstance().getCookie(origin) }.getOrNull()
            },
            socketConnector = { wsUrl, origin, cookie, host, listener ->
                openOkHttpEventSocket(wsUrl, origin, cookie, host, listener)
            },
            scheduler = object : ReconnectScheduler {
                override fun schedule(delayMs: Long, task: () -> Unit) {
                    cancelAll()
                    val r = Runnable {
                        pendingRunnable = null
                        task()
                    }
                    pendingRunnable = r
                    handler.postDelayed(r, delayMs)
                }

                override fun cancelAll() {
                    pendingRunnable?.let { handler.removeCallbacks(it) }
                    pendingRunnable = null
                }
            },
            hasConfiguredProfiles = { GatewayStore.hasSavedProfiles(applicationContext) },
            onStartForeground = { promoteToForeground() },
            onStopService = { demoteAndStopSelf() },
            onAlertFrame = ::handleEventFrame,
            isAllowedEndpoint = { origin -> GatewayStore.isEndpointConfigured(applicationContext, origin) }
        )
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        ensureChannels(this)
        return controller.onStartCommand(
            action = intent?.action,
            explicitBaseUrl = intent?.getStringExtra(EXTRA_BASE_URL)
        )
    }

    override fun onTimeout(startId: Int) {
        handleForegroundServiceTimeout()
    }

    override fun onTimeout(startId: Int, fgsType: Int) {
        handleForegroundServiceTimeout()
    }

    private fun handleForegroundServiceTimeout() {
        if (::controller.isInitialized) {
            controller.onForegroundTimeout()
        } else {
            pendingRunnable?.let { handler.removeCallbacks(it) }
            pendingRunnable = null
            demoteAndStopSelf()
        }
    }

    private fun demoteAndStopSelf() {
        if (isInForeground) {
            isInForeground = false
            runCatching { stopForeground(STOP_FOREGROUND_REMOVE) }
        } else {
            runCatching { stopForeground(STOP_FOREGROUND_REMOVE) }
        }
        runCatching { stopSelf() }
    }

    override fun onDestroy() {
        isInForeground = false
        val noProfiles = !GatewayStore.hasSavedProfiles(applicationContext)
        if (::controller.isInitialized) {
            controller.onDestroy(clearPersistedUrl = noProfiles)
        } else if (noProfiles) {
            clearPersistedLastUrl(applicationContext)
        }
        super.onDestroy()
    }

    private fun promoteToForeground() {
        val ongoing = NotificationCompat.Builder(this, CHANNEL_BG_SYNC)
            .setSmallIcon(R.mipmap.ic_launcher)
            .setContentTitle("AnGe-Gravity")
            .setContentText("正在监听任务完成与审批提醒")
            .setPriority(NotificationCompat.PRIORITY_MIN)
            .setOngoing(true)
            .setSilent(true)
            .setShowWhen(false)
            .build()

        runCatching {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                startForeground(
                    ONGOING_NOTIFICATION_ID,
                    ongoing,
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
                )
            } else {
                startForeground(ONGOING_NOTIFICATION_ID, ongoing)
            }
            isInForeground = true
        }
    }

    private fun openOkHttpEventSocket(
        wsUrl: String,
        origin: String,
        cookie: String?,
        host: String,
        listener: ManagedSocketListener
    ): ManagedEventSocket {
        val client = buildOkHttpClient(host)
        val reqBuilder = Request.Builder()
            .url(wsUrl)
            .header("Origin", origin)
        if (!cookie.isNullOrBlank()) {
            reqBuilder.header("Cookie", cookie)
        }

        val ws = client.newWebSocket(reqBuilder.build(), object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                listener.onOpen()
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                listener.onMessage(text)
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                runCatching { webSocket.close(1000, null) }
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                listener.onClosed(code, reason)
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                listener.onFailure(response?.code)
            }
        })

        return object : ManagedEventSocket {
            override fun close(code: Int, reason: String?) {
                runCatching { ws.close(code, reason) }
            }

            override fun cancel() {
                runCatching { ws.cancel() }
            }
        }
    }

    private fun handleEventFrame(origin: String, raw: String) {
        val frame = runCatching { JSONObject(raw) }.getOrNull() ?: return
        if (frame.optString("type") != "alert") return
        val alert = frame.optJSONObject("alert") ?: return
        val eventId = alert.optString("eventId", frame.optString("eventId", "")).trim()
        // The socket origin and the verified pairing must agree. A frame from
        // one configured server cannot target another saved gateway.
        fun identity(vararg aliases: String): String? =
            listOf(alert, frame).flatMap { item ->
                aliases.mapNotNull { key -> if (item.has(key)) (item.opt(key) as? String)?.trim().orEmpty() else null }
            }.distinct().singleOrNull()?.takeIf { it.isNotEmpty() }
        val nodeId = identity("nodeId", "sourceNodeId", "node_id", "node") ?: return
        val gatewayId = identity("gatewayId", "gateway_id", "gw") ?: return
        if (!GatewayStore.isEndpointConfigured(applicationContext, origin, gatewayId)) return
        val kind = alert.optString("kind", "done")
        val cascadeId = alert.optString("cascadeId", "")
        val convTitle = alert.optString("conversationTitle", "").trim()
        val workspace = alert.optString("workspaceName", "").trim()
        val summary = alert.optString("summary", "").trim()
        val rawTitle = alert.optString("title", "").trim()
        val rawBody = alert.optString("body", "").trim()

        val heading = when (kind) {
            "action" -> "需要审批确认"
            "error" -> "任务异常提醒"
            else -> "任务已完成"
        }
        val title = when {
            convTitle.isNotEmpty() && workspace.isNotEmpty() -> "[$workspace] $convTitle"
            convTitle.isNotEmpty() -> convTitle
            rawTitle.isNotEmpty() -> rawTitle
            else -> heading
        }
        val detail = summary.ifEmpty { rawBody }
        val body = if (detail.isNotEmpty()) "$heading · $detail" else heading

        showTaskNotification(
            context = applicationContext,
            title = title,
            body = body,
            kind = kind,
            cascadeId = cascadeId,
            eventId = eventId,
            nodeId = nodeId,
            gatewayId = gatewayId
        )
    }

    private fun buildOkHttpClient(host: String): OkHttpClient {
        val builder = OkHttpClient.Builder()
            .pingInterval(20, TimeUnit.SECONDS)
            .connectTimeout(12, TimeUnit.SECONDS)
            .readTimeout(0, TimeUnit.MILLISECONDS)

        if (PairingLinkParser.isPrivateOrLocalHost(host)) {
            runCatching {
                val trustAll = object : X509TrustManager {
                    override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) {}
                    override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) {}
                    override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
                }
                val ssl = SSLContext.getInstance("TLS").apply {
                    init(null, arrayOf<TrustManager>(trustAll), SecureRandom())
                }
                builder.sslSocketFactory(ssl.socketFactory, trustAll)
                builder.hostnameVerifier { _, _ -> true }
            }
        }
        return builder.build()
    }

    companion object {
        const val CHANNEL_ALERTS = "agy_task_alerts"
        const val CHANNEL_BG_SYNC = "agy_bg_sync"
        const val ACTION_STOP = "com.antigravity.mobile.action.STOP_BG_EVENTS"
        const val EXTRA_BASE_URL = "base_url"
        const val EXTRA_OPEN_CASCADE_ID = "open_cascade_id"
        const val EXTRA_OPEN_EVENT_ID = "open_event_id"
        const val EXTRA_OPEN_NODE_ID = "open_node_id"
        const val EXTRA_OPEN_GATEWAY_ID = "open_gateway_id"
        private const val ONGOING_NOTIFICATION_ID = 41001
        private const val TASK_NOTIFICATION_ID = 42000
        private const val PREFS_NAME = "agy_notif_service"
        private const val KEY_LAST_URL = "last_base_url"

        private val dedupLock = Any()
        private var lastDedupKey: String = ""
        private var lastDedupAt: Long = 0L

        fun clearPersistedLastUrl(context: Context) {
            context.applicationContext
                .getSharedPreferences(PREFS_NAME, MODE_PRIVATE)
                .edit()
                .remove(KEY_LAST_URL)
                .apply()
        }

        fun ensureChannels(context: Context) {
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
            val nm = context.getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager ?: return

            val alertChannel = NotificationChannel(
                CHANNEL_ALERTS,
                "任务完成与审批提醒",
                NotificationManager.IMPORTANCE_HIGH
            ).apply {
                description = "AI 任务完成、需要审批或异常时的锁屏提醒"
                enableVibration(true)
                lockscreenVisibility = android.app.Notification.VISIBILITY_PUBLIC
            }
            nm.createNotificationChannel(alertChannel)

            val bgChannel = NotificationChannel(
                CHANNEL_BG_SYNC,
                "后台任务连接状态",
                NotificationManager.IMPORTANCE_MIN
            ).apply {
                description = "保持与电脑端 aggy 网关的轻量通知连接"
                setShowBadge(false)
                enableVibration(false)
                setSound(null, null)
            }
            nm.createNotificationChannel(bgChannel)
        }

        fun syncStart(context: Context, baseUrl: String) {
            val appCtx = context.applicationContext
            val clean = baseUrl.trim()
            if (clean.isEmpty()) {
                clearPersistedLastUrl(appCtx)
                runCatching { appCtx.stopService(Intent(appCtx, GatewayNotificationService::class.java)) }
                return
            }
            if (!GatewayStore.hasSavedProfiles(appCtx)) {
                syncStop(appCtx)
                return
            }
            if (!GatewayStore.isEndpointConfigured(appCtx, clean)) {
                clearPersistedLastUrl(appCtx)
                runCatching { appCtx.stopService(Intent(appCtx, GatewayNotificationService::class.java)) }
                return
            }
            val parsed = runCatching { URI(clean) }.getOrNull()
            val scheme = parsed?.scheme?.lowercase()
            val rawHost = parsed?.host?.takeIf { it.isNotBlank() }
            if (parsed == null || (scheme != "http" && scheme != "https") || rawHost == null) {
                clearPersistedLastUrl(appCtx)
                runCatching { appCtx.stopService(Intent(appCtx, GatewayNotificationService::class.java)) }
                return
            }
            val bareHost = rawHost.trim('[', ']')
            if (BackgroundEventsPolicy.isPureRelayHost(bareHost)) {
                clearPersistedLastUrl(appCtx)
                runCatching { appCtx.stopService(Intent(appCtx, GatewayNotificationService::class.java)) }
                return
            }
            val wireHost = if (bareHost.contains(':')) "[$bareHost]" else bareHost
            val isDefaultPort = (scheme == "https" && parsed.port == 443) || (scheme == "http" && parsed.port == 80)
            val portPart = if (parsed.port > 0 && !isDefaultPort) ":${parsed.port}" else ""
            val origin = "$scheme://$wireHost$portPart"
            val cookie = runCatching { CookieManager.getInstance().getCookie(origin) }.getOrNull()?.trim().orEmpty()
            val authCookieFp = BackgroundEventsPolicy.extractAuthCookieFingerprint(cookie)
            if (!PairingLinkParser.isPrivateOrLocalHost(bareHost) && authCookieFp.isEmpty()) {
                clearPersistedLastUrl(appCtx)
                runCatching { appCtx.stopService(Intent(appCtx, GatewayNotificationService::class.java)) }
                return
            }
            if (BackgroundEventsPolicy.isBlockedByTerminalState(bareHost, origin, cookie)) {
                clearPersistedLastUrl(appCtx)
                runCatching { appCtx.stopService(Intent(appCtx, GatewayNotificationService::class.java)) }
                return
            }
            ensureChannels(appCtx)
            val intent = Intent(appCtx, GatewayNotificationService::class.java).apply {
                putExtra(EXTRA_BASE_URL, origin)
            }
            runCatching {
                ContextCompat.startForegroundService(appCtx, intent)
            }
        }

        fun syncStop(context: Context) {
            val appCtx = context.applicationContext
            clearPersistedLastUrl(appCtx)
            runCatching {
                appCtx.stopService(Intent(appCtx, GatewayNotificationService::class.java))
            }
        }

        fun showTaskNotification(
            context: Context,
            title: String,
            body: String,
            kind: String,
            cascadeId: String,
            eventId: String = "",
            nodeId: String = "",
            gatewayId: String = ""
        ) {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                val granted = ContextCompat.checkSelfPermission(
                    context,
                    Manifest.permission.POST_NOTIFICATIONS
                ) == PackageManager.PERMISSION_GRANTED
                if (!granted) return
            }
            ensureChannels(context)

            val cleanTitle = title.trim().ifEmpty { "AnGe-Gravity" }
            val cleanBody = body.trim().ifEmpty { "任务状态已更新" }
            val cleanCascadeId = cascadeId.trim()
            val cleanEventId = eventId.trim()
            val cleanNodeId = nodeId.trim()
            val cleanGatewayId = gatewayId.trim()
            val dedupKey = if (cleanEventId.isNotEmpty()) {
                "ev|$cleanGatewayId|$cleanNodeId|$cleanCascadeId|$cleanEventId"
            } else {
                "$kind|$cleanGatewayId|$cleanNodeId|$cleanCascadeId|$cleanTitle|$cleanBody"
            }
            val now = System.currentTimeMillis()
            synchronized(dedupLock) {
                if (dedupKey == lastDedupKey && now - lastDedupAt < 3_500L) {
                    return
                }
                lastDedupKey = dedupKey
                lastDedupAt = now
            }

            val tag = taskNotificationKey(cleanGatewayId, cleanNodeId, cleanCascadeId)
            val launchIntent = Intent(context, MainActivity::class.java).apply {
                action = "${context.packageName}.OPEN_TASK.$tag"
                flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
                if (cleanCascadeId.isNotEmpty()) {
                    putExtra(EXTRA_OPEN_CASCADE_ID, cleanCascadeId)
                }
                if (cleanEventId.isNotEmpty()) {
                    putExtra(EXTRA_OPEN_EVENT_ID, cleanEventId)
                }
                if (cleanNodeId.isNotEmpty()) {
                    putExtra(EXTRA_OPEN_NODE_ID, cleanNodeId)
                }
                if (cleanGatewayId.isNotEmpty()) {
                    putExtra(EXTRA_OPEN_GATEWAY_ID, cleanGatewayId)
                }
            }
            val pendingIntent = PendingIntent.getActivity(
                context,
                TASK_NOTIFICATION_ID,
                launchIntent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
            )

            val notification = NotificationCompat.Builder(context, CHANNEL_ALERTS)
                .setSmallIcon(R.mipmap.ic_launcher)
                .setContentTitle(cleanTitle)
                .setContentText(cleanBody)
                .setStyle(NotificationCompat.BigTextStyle().bigText(cleanBody))
                .setPriority(NotificationCompat.PRIORITY_HIGH)
                .setCategory(NotificationCompat.CATEGORY_MESSAGE)
                .setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
                .setDefaults(NotificationCompat.DEFAULT_ALL)
                .setAutoCancel(true)
                .setContentIntent(pendingIntent)
                .build()

            runCatching {
                NotificationManagerCompat.from(context).notify(tag, TASK_NOTIFICATION_ID, notification)
            }
        }
    }
}
