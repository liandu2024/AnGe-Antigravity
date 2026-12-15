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
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLContext
import javax.net.ssl.TrustManager
import javax.net.ssl.X509TrustManager

class GatewayNotificationService : Service() {

    private val handler = Handler(Looper.getMainLooper())
    private var currentBaseUrl: String? = null
    private var webSocket: WebSocket? = null
    private var reconnectDelayMs = 3_000L
    private var isStopped = false

    private val reconnectRunnable = Runnable {
        if (!isStopped) {
            connectSocket()
        }
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        ensureChannels(this)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        ensureChannels(this)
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
        }

        val nextUrl = intent?.getStringExtra(EXTRA_BASE_URL)?.trim()?.takeIf { it.isNotEmpty() }
            ?: getSharedPreferences(PREFS_NAME, MODE_PRIVATE).getString(KEY_LAST_URL, null)

        if (nextUrl != null) {
            getSharedPreferences(PREFS_NAME, MODE_PRIVATE).edit().putString(KEY_LAST_URL, nextUrl).apply()
            if (nextUrl != currentBaseUrl || webSocket == null) {
                currentBaseUrl = nextUrl
                reconnectDelayMs = 3_000L
                connectSocket()
            }
        }
        return START_STICKY
    }

    override fun onDestroy() {
        isStopped = true
        handler.removeCallbacks(reconnectRunnable)
        runCatching { webSocket?.close(1000, "service destroyed") }
        webSocket = null
        super.onDestroy()
    }

    private fun connectSocket() {
        handler.removeCallbacks(reconnectRunnable)
        runCatching { webSocket?.cancel() }
        webSocket = null

        val base = currentBaseUrl?.trim()?.takeIf { it.isNotEmpty() } ?: return
        val parsed = runCatching { URI(base) }.getOrNull() ?: return
        val scheme = parsed.scheme?.lowercase() ?: return
        val host = parsed.host ?: return
        val wsScheme = if (scheme == "https") "wss" else "ws"
        val portPart = if (parsed.port > 0) ":${parsed.port}" else ""
        val origin = "$scheme://$host$portPart"
        val wsUrl = "$wsScheme://$host$portPart/gateway/events"

        val cookie = runCatching { CookieManager.getInstance().getCookie(origin) }.getOrNull().orEmpty()
        if (cookie.isBlank() && !PairingLinkParser.isPrivateOrLocalHost(host)) {
            scheduleReconnect()
            return
        }

        val client = buildOkHttpClient(host)
        val reqBuilder = Request.Builder()
            .url(wsUrl)
            .header("Origin", origin)
        if (cookie.isNotBlank()) {
            reqBuilder.header("Cookie", cookie)
        }

        webSocket = client.newWebSocket(reqBuilder.build(), object : WebSocketListener() {
            override fun onOpen(ws: WebSocket, response: Response) {
                reconnectDelayMs = 3_000L
            }

            override fun onMessage(ws: WebSocket, text: String) {
                handleEventFrame(text)
            }

            override fun onClosing(ws: WebSocket, code: Int, reason: String) {
                ws.close(1000, null)
            }

            override fun onClosed(ws: WebSocket, code: Int, reason: String) {
                if (!isStopped && ws === webSocket) {
                    webSocket = null
                    scheduleReconnect()
                }
            }

            override fun onFailure(ws: WebSocket, t: Throwable, response: Response?) {
                if (!isStopped && ws === webSocket) {
                    webSocket = null
                    scheduleReconnect()
                }
            }
        })
    }

    private fun scheduleReconnect() {
        if (isStopped) return
        handler.removeCallbacks(reconnectRunnable)
        handler.postDelayed(reconnectRunnable, reconnectDelayMs)
        reconnectDelayMs = (reconnectDelayMs * 2).coerceAtMost(25_000L)
    }

    private fun handleEventFrame(raw: String) {
        val frame = runCatching { JSONObject(raw) }.getOrNull() ?: return
        if (frame.optString("type") != "alert") return
        val alert = frame.optJSONObject("alert") ?: return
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
            cascadeId = cascadeId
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
        const val EXTRA_BASE_URL = "base_url"
        const val EXTRA_OPEN_CASCADE_ID = "open_cascade_id"
        private const val ONGOING_NOTIFICATION_ID = 41001
        private const val PREFS_NAME = "agy_notif_service"
        private const val KEY_LAST_URL = "last_base_url"

        private val dedupLock = Any()
        private var lastDedupKey: String = ""
        private var lastDedupAt: Long = 0L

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
                description = "保持与电脑端 agy 网关的轻量通知连接"
                setShowBadge(false)
                enableVibration(false)
                setSound(null, null)
            }
            nm.createNotificationChannel(bgChannel)
        }

        fun syncStart(context: Context, baseUrl: String) {
            val clean = baseUrl.trim()
            if (clean.isEmpty()) return
            ensureChannels(context)
            val intent = Intent(context, GatewayNotificationService::class.java).apply {
                putExtra(EXTRA_BASE_URL, clean)
            }
            runCatching {
                ContextCompat.startForegroundService(context, intent)
            }
        }

        fun showTaskNotification(
            context: Context,
            title: String,
            body: String,
            kind: String,
            cascadeId: String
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
            val dedupKey = "$kind|$cascadeId|$cleanTitle|$cleanBody"
            val now = System.currentTimeMillis()
            synchronized(dedupLock) {
                if (dedupKey == lastDedupKey && now - lastDedupAt < 3_500L) {
                    return
                }
                lastDedupKey = dedupKey
                lastDedupAt = now
            }

            val launchIntent = Intent(context, MainActivity::class.java).apply {
                flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
                if (cascadeId.isNotBlank()) {
                    putExtra(EXTRA_OPEN_CASCADE_ID, cascadeId)
                }
            }
            val notifId = if (cascadeId.isNotBlank()) {
                42000 + (cascadeId.hashCode() and 0x0FFF)
            } else {
                (System.currentTimeMillis() % 10000).toInt() + 42000
            }
            val pendingIntent = PendingIntent.getActivity(
                context,
                notifId,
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
                NotificationManagerCompat.from(context).notify(notifId, notification)
            }
        }
    }
}
