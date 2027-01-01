package com.antigravity.mobile

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Bundle
import android.webkit.CookieManager
import android.webkit.PermissionRequest
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebView
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.browser.customtabs.CustomTabsIntent
import androidx.compose.foundation.background
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.core.content.ContextCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import com.antigravity.mobile.data.CascadeNavigationTracker
import com.antigravity.mobile.data.EndpointFailoverTracker
import com.antigravity.mobile.data.GatewayStore
import com.antigravity.mobile.data.PairingLinkParser
import com.antigravity.mobile.data.PendingCascadeNavigation
import com.antigravity.mobile.data.PkceHelper
import com.antigravity.mobile.ui.AnGeGravityTheme
import com.antigravity.mobile.ui.AndroidWebThemeUpdate
import com.antigravity.mobile.ui.GatewaySetupScreen
import com.antigravity.mobile.ui.NativeFloatingToastData
import com.antigravity.mobile.ui.NativeTopFloatingToastHost
import com.antigravity.mobile.ui.WarmPrecisionColors
import com.antigravity.mobile.ui.WebWorkbenchView
import java.net.URI

class MainActivity : ComponentActivity() {
    private lateinit var store: GatewayStore

    private var showHostManager by mutableStateOf(false)
    private var webTheme by mutableStateOf<AndroidWebThemeUpdate?>(null)
    private var isVideoFullscreen by mutableStateOf(false)
    private var activeWebView: WebView? = null
    private var loadedPageNonce: Long? = null
    private var toast by mutableStateOf<NativeFloatingToastData?>(null)

    // In-memory only PKCE verifier for active mobile OIDC login flow (never persisted).
    private var pendingOidcVerifier: String? = null
    private var pendingOidcOrigin: String? = null

    private var pendingFileCallback: ValueCallback<Array<Uri>>? = null
    private var pendingWebPermissionRequest: PermissionRequest? = null
    private val cascadeNavigationTracker = CascadeNavigationTracker()

    private val notificationPermissionLauncher =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { _ -> }

    private val fileChooserLauncher =
        registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
            val callback = pendingFileCallback ?: return@registerForActivityResult
            pendingFileCallback = null
            if (result.resultCode != RESULT_OK) {
                callback.onReceiveValue(null)
                return@registerForActivityResult
            }
            val data = result.data
            val uris = buildList {
                data?.clipData?.let { clip ->
                    for (i in 0 until clip.itemCount) {
                        clip.getItemAt(i).uri?.let(::add)
                    }
                }
                if (isEmpty()) {
                    data?.data?.let(::add)
                }
            }
            callback.onReceiveValue(if (uris.isEmpty()) null else uris.toTypedArray())
        }

    private val mediaPermissionLauncher =
        registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { grants ->
            val req = pendingWebPermissionRequest ?: return@registerForActivityResult
            pendingWebPermissionRequest = null
            val grantedResources = req.resources.filter { resource ->
                when (resource) {
                    PermissionRequest.RESOURCE_AUDIO_CAPTURE ->
                        grants[Manifest.permission.RECORD_AUDIO] == true ||
                            hasPermission(Manifest.permission.RECORD_AUDIO)
                    PermissionRequest.RESOURCE_VIDEO_CAPTURE ->
                        grants[Manifest.permission.CAMERA] == true ||
                            hasPermission(Manifest.permission.CAMERA)
                    else -> true
                }
            }
            if (grantedResources.isNotEmpty()) {
                req.grant(grantedResources.toTypedArray())
            } else {
                req.deny()
            }
        }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()

        store = GatewayStore(applicationContext)
        GatewayNotificationService.ensureChannels(applicationContext)
        requestNotificationPermissionIfNeeded()
        handleIntent(intent)

        setContent {
            val state by store.state.collectAsState()
            val systemDark = isSystemInDarkTheme()
            val effectiveDark = webTheme?.isDark ?: systemDark
            val backdrop = webTheme?.backgroundColor
                ?: if (effectiveDark) WarmPrecisionColors.DarkBgBase else WarmPrecisionColors.LightBgBase

            LaunchedEffect(effectiveDark, isVideoFullscreen) {
                val controller = WindowCompat.getInsetsController(window, window.decorView)
                controller.isAppearanceLightStatusBars = !effectiveDark
                controller.isAppearanceLightNavigationBars = !effectiveDark
                if (isVideoFullscreen) {
                    controller.systemBarsBehavior =
                        WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
                    controller.hide(WindowInsetsCompat.Type.systemBars())
                } else {
                    controller.show(WindowInsetsCompat.Type.systemBars())
                }
            }

            AnGeGravityTheme(darkTheme = effectiveDark) {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .background(backdrop)
                ) {
                    val launchUrl = state.buildLaunchUrl()
                    LaunchedEffect(launchUrl, state.profiles.isEmpty(), state.isAutoFailoverHop) {
                        if (launchUrl.isNullOrBlank() || state.profiles.isEmpty()) {
                            GatewayNotificationService.syncStop(applicationContext)
                        } else if (!state.isAutoFailoverHop) {
                            GatewayNotificationService.syncStart(applicationContext, launchUrl)
                        }
                    }
                    if (launchUrl != null) {
                        WebWorkbenchView(
                            launchUrl = launchUrl,
                            reloadNonce = state.reloadNonce,
                            allowedHosts = state.allowedHosts,
                            fallbackEndpoint = state.nextFallbackEndpoint(),
                            activeProfileId = state.activeProfileId,
                            manualRoundNonce = state.manualRoundNonce,
                            candidateEndpoints = state.candidateEndpoints,
                            onAutoFailoverEndpoint = { endpoint -> store.autoFailoverToEndpoint(endpoint) },
                            onThemeChanged = { update -> webTheme = update },
                            onFullscreenChanged = { fs -> isVideoFullscreen = fs },
                            onOpenHostManager = { showHostManager = true },
                            onStartOidcLogin = { startUrl -> startMobileOidcLogin(startUrl) },
                            verifiedGatewayId = state.activeProfile?.verifiedGatewayId,
                            onAuthSessionChanged = { origin, gatewayId, gatewayName, username, authenticated ->
                                store.recordAuthSession(
                                    pageOrigin = origin,
                                    gatewayId = gatewayId,
                                    gatewayName = gatewayName,
                                    username = username,
                                    authenticated = authenticated
                                )
                                if (authenticated) {
                                    GatewayNotificationService.syncStart(applicationContext, origin)
                                } else {
                                    GatewayNotificationService.syncStop(applicationContext)
                                }
                            },
                            onCascadeNavAck = { eid ->
                                val nav = cascadeNavigationTracker.pending
                                val view = activeWebView
                                if (view != null && nav != null && nav.eventId == eid && canDeliver(view, nav.gatewayId)) {
                                    cascadeNavigationTracker.acknowledge("ACK:$eid", eid)
                                }
                            },
                            onSwitchEndpoint = { endpoint -> store.switchEndpoint(endpoint) },
                            onReloadRequested = { store.triggerReload() },
                            onRequestFileChooser = { callback, params ->
                                openFileChooser(callback, params)
                            },
                            onRequestMediaPermission = { request ->
                                handleWebMediaPermission(request)
                            },
                            onWebViewReady = { wv ->
                                activeWebView = wv
                                loadedPageNonce = null
                                if (wv == null) {
                                    cascadeNavigationTracker.resetInFlight()
                                } else {
                                    attemptDeliverPendingCascade(wv, remainingRetries = 12)
                                }
                            },
                            onPageLoaded = { wv, _ ->
                                if (wv === activeWebView) loadedPageNonce = state.reloadNonce
                                cascadeNavigationTracker.resetInFlight()
                                attemptDeliverPendingCascade(wv, remainingRetries = 12)
                            },
                            onExitApp = { finish() }
                        )

                        if (showHostManager) {
                            GatewaySetupScreen(
                                state = state,
                                isModal = true,
                                onConnectHost = { primary, fallback, name, gwId, verified ->
                                    store.connectHost(primary, fallback, name, gwId, verified)
                                    showHostManager = false
                                },
                                onSelectProfile = { id ->
                                    store.selectProfile(id)
                                    showHostManager = false
                                },
                                onRemoveProfile = { id -> store.removeProfile(id) },
                                onReload = {
                                    store.triggerReload()
                                    showHostManager = false
                                },
                                onSwitchFallback = { fb ->
                                    store.switchEndpoint(fb)
                                    showHostManager = false
                                },
                                onClearCache = {
                                    activeWebView?.clearCache(true)
                                    store.triggerReload()
                                },
                                onDismiss = { showHostManager = false }
                            )
                        }
                    } else {
                        GatewaySetupScreen(
                            state = state,
                            isModal = false,
                            onConnectHost = { primary, fallback, name, gwId, verified ->
                                store.connectHost(primary, fallback, name, gwId, verified)
                            },
                            onSelectProfile = { id -> store.selectProfile(id) },
                            onRemoveProfile = { id -> store.removeProfile(id) },
                            onReload = { store.triggerReload() },
                            onSwitchFallback = { fb -> store.switchEndpoint(fb) },
                            onClearCache = { activeWebView?.clearCache(true) },
                            onDismiss = null
                        )
                    }
                    NativeTopFloatingToastHost(
                        toast = toast,
                        onDismiss = { toast = null },
                        modifier = Modifier.align(Alignment.TopCenter).windowInsetsPadding(WindowInsets.systemBars)
                    )
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleIntent(intent)
    }

    override fun onResume() {
        super.onResume()
        AppSelfUpdater.resumePendingInstallIfAllowed(this)
    }

    override fun onPause() {
        super.onPause()
        CookieManager.getInstance().flush()
    }

    private fun startMobileOidcLogin(rawStartUrl: String) {
        val currentBase = store.state.value.currentBaseUrl ?: return
        val expectedOrigin = EndpointFailoverTracker.extractOriginBaseUrl(currentBase) ?: return
        val startOrigin = EndpointFailoverTracker.extractOriginBaseUrl(rawStartUrl) ?: return
        if (!expectedOrigin.equals(startOrigin, ignoreCase = true)) {
            toast = NativeFloatingToastData(message = "OIDC 登录地址与当前网关不一致", isError = true)
            return
        }

        val pkce = PkceHelper.generate()
        pendingOidcVerifier = pkce.verifier
        pendingOidcOrigin = expectedOrigin

        val parsedStart = Uri.parse(rawStartUrl)
        val uriBuilder = parsedStart.buildUpon()
        if (parsedStart.getQueryParameter("client").isNullOrBlank()) {
            uriBuilder.appendQueryParameter("client", "mobile")
        }
        val fullUri = uriBuilder
            .appendQueryParameter("code_challenge", pkce.challenge)
            .appendQueryParameter("code_challenge_method", "S256")
            .build()

        runCatching {
            val customTabs = CustomTabsIntent.Builder().setShowTitle(true).build()
            customTabs.launchUrl(this, fullUri)
        }.onFailure {
            runCatching {
                startActivity(Intent(Intent.ACTION_VIEW, fullUri))
            }.onFailure {
                pendingOidcVerifier = null
                pendingOidcOrigin = null
                toast = NativeFloatingToastData(message = "无法打开系统浏览器完成 OIDC 登录", isError = true)
            }
        }
    }

    private fun handleOidcCallbackUri(uri: Uri) {
        val verifier = pendingOidcVerifier
        val expectedOrigin = pendingOidcOrigin
        pendingOidcVerifier = null
        pendingOidcOrigin = null

        val errCode = uri.getQueryParameter("error")?.trim().orEmpty()
        if (errCode.isNotEmpty()) {
            val message = uri.getQueryParameter("message")?.trim().orEmpty()
            val display = when (errCode) {
                "oidc_conflict" -> {
                    val field = if (uri.getQueryParameter("conflict_field") == "email") "邮箱" else "用户名"
                    "该 OIDC 账号的${field}已被现有账号占用，已拒绝自动合并，请联系管理员处理"
                }
                else -> message.ifEmpty { "OIDC 登录失败 ($errCode)" }
            }
            toast = NativeFloatingToastData(message = display, isError = true)
            return
        }

        val code = uri.getQueryParameter("code")?.trim().orEmpty()
        if (code.isEmpty() || verifier.isNullOrEmpty()) {
            toast = NativeFloatingToastData(message = "OIDC 回调缺少有效凭据，请重新登录", isError = true)
            return
        }

        val wv = activeWebView
        val currentOrigin = EndpointFailoverTracker.extractOriginBaseUrl(wv?.url)
        if (wv == null || (expectedOrigin != null && currentOrigin != null && !expectedOrigin.equals(currentOrigin, ignoreCase = true))) {
            toast = NativeFloatingToastData(message = "当前网关页面已切换，请重新发起 OIDC 登录", isError = true)
            return
        }

        val codeLit = CascadeNavigationTracker.jsStringLiteral(code)
        val verLit = CascadeNavigationTracker.jsStringLiteral(verifier)
        wv.post {
            wv.evaluateJavascript(
                "(function(){if(typeof window.__agyCompleteMobileOidc==='function'){window.__agyCompleteMobileOidc($codeLit,$verLit);}})();",
                null
            )
        }
    }

    private fun handleIntent(intent: Intent?) {
        if (intent == null) return
        if (intent.hasExtra(GatewayNotificationService.EXTRA_OPEN_CASCADE_ID) || intent.hasExtra("cascadeId")) {
            val fields = intent.extras?.keySet().orEmpty().associateWith { intent.getStringExtra(it).orEmpty() }
            val urls = listOfNotNull(intent.dataString, fields["url"], fields["deeplink"])
            val nav = PendingCascadeNavigation.fromNotification(fields, urls) ?: return
            if (!store.routeToGatewayForNotification(nav.gatewayId, urls.firstOrNull(), nav.cascadeId, nav.nodeId)) return
            if (cascadeNavigationTracker.enqueue(nav.cascadeId, nav.eventId, nav.nodeId, nav.gatewayId) != null) {
                activeWebView?.let { attemptDeliverPendingCascade(it, remainingRetries = 12) }
            }
            return
        }

        val uri = intent.data ?: return
        val scheme = uri.scheme?.lowercase().orEmpty()
        val host = uri.host?.lowercase().orEmpty()
        if (scheme == "agy" && host == "auth" && uri.path?.startsWith("/callback") == true) {
            handleOidcCallbackUri(uri)
            return
        }
        if ((scheme == "agy" || scheme == "multigravity" || scheme == "antigravity") && host == "pair") {
            toast = NativeFloatingToastData(
                message = "二维码配对已在 v2.0 下线，请直接输入网关地址使用账号密码或 OIDC 登录",
                isError = true
            )
            return
        }

        val dataString = intent.dataString ?: return
        if (store.handleIncomingUri(dataString)) {
            showHostManager = false
        }
    }

    private fun canDeliver(view: WebView, gatewayId: String?): Boolean {
        val current = store.state.value
        return view === activeWebView && loadedPageNonce == current.reloadNonce &&
            store.canDeliverNotificationToActiveGateway(gatewayId) &&
            EndpointFailoverTracker.extractOriginBaseUrl(view.url)?.equals(
                EndpointFailoverTracker.extractOriginBaseUrl(current.currentBaseUrl), ignoreCase = true
            ) == true
    }

    private fun attemptDeliverPendingCascade(wv: WebView?, remainingRetries: Int) {
        val targetWv = wv ?: activeWebView ?: return
        val nav = cascadeNavigationTracker.pending ?: return
        if (!store.canDeliverNotificationToActiveGateway(nav.gatewayId)) {
            cascadeNavigationTracker.cancelPending(nav.eventId)
            return
        }
        if (!canDeliver(targetWv, nav.gatewayId) || !cascadeNavigationTracker.tryBeginAttempt(nav.eventId)) return
        val js = CascadeNavigationTracker.buildDispatchScript(nav)
        targetWv.post {
            if (!canDeliver(targetWv, nav.gatewayId) || cascadeNavigationTracker.pending != nav) {
                cascadeNavigationTracker.finishAttempt(nav.eventId)
                return@post
            }
            targetWv.evaluateJavascript(js) { rawResult ->
                cascadeNavigationTracker.finishAttempt(nav.eventId)
                if (!canDeliver(targetWv, nav.gatewayId)) return@evaluateJavascript
                if (cascadeNavigationTracker.acknowledge(rawResult, nav.eventId)) {
                    return@evaluateJavascript
                }
                if (remainingRetries > 0 && cascadeNavigationTracker.pending?.eventId == nav.eventId) {
                    targetWv.postDelayed(
                        { attemptDeliverPendingCascade(targetWv, remainingRetries - 1) },
                        350L
                    )
                }
            }
        }
    }

    private fun requestNotificationPermissionIfNeeded() {
        if (android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.TIRAMISU) {
            if (!hasPermission(Manifest.permission.POST_NOTIFICATIONS)) {
                notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
    }

    private fun openFileChooser(
        callback: ValueCallback<Array<Uri>>,
        params: WebChromeClient.FileChooserParams
    ) {
        pendingFileCallback?.onReceiveValue(null)
        pendingFileCallback = callback

        val acceptTypes = params.acceptTypes
            ?.map { it.trim() }
            ?.filter { it.isNotEmpty() }
            .orEmpty()

        val intent = Intent(Intent.ACTION_GET_CONTENT).apply {
            addCategory(Intent.CATEGORY_OPENABLE)
            putExtra(Intent.EXTRA_ALLOW_MULTIPLE, params.mode == WebChromeClient.FileChooserParams.MODE_OPEN_MULTIPLE)
            when {
                acceptTypes.isEmpty() -> type = "*/*"
                acceptTypes.size == 1 && acceptTypes[0].contains('/') -> type = acceptTypes[0]
                else -> {
                    type = "*/*"
                    val mimeList = acceptTypes.filter { it.contains('/') }.toTypedArray()
                    if (mimeList.isNotEmpty()) {
                        putExtra(Intent.EXTRA_MIME_TYPES, mimeList)
                    }
                }
            }
        }

        runCatching {
            fileChooserLauncher.launch(Intent.createChooser(intent, "选择文件"))
        }.onFailure {
            pendingFileCallback?.onReceiveValue(null)
            pendingFileCallback = null
        }
    }

    private fun handleWebMediaPermission(request: PermissionRequest) {
        val needed = mutableListOf<String>()
        for (res in request.resources) {
            if (res == PermissionRequest.RESOURCE_AUDIO_CAPTURE && !hasPermission(Manifest.permission.RECORD_AUDIO)) {
                needed.add(Manifest.permission.RECORD_AUDIO)
            }
            if (res == PermissionRequest.RESOURCE_VIDEO_CAPTURE && !hasPermission(Manifest.permission.CAMERA)) {
                needed.add(Manifest.permission.CAMERA)
            }
        }
        if (needed.isEmpty()) {
            request.grant(request.resources)
        } else {
            pendingWebPermissionRequest?.deny()
            pendingWebPermissionRequest = request
            mediaPermissionLauncher.launch(needed.toTypedArray())
        }
    }

    private fun hasPermission(permission: String): Boolean {
        return ContextCompat.checkSelfPermission(this, permission) == PackageManager.PERMISSION_GRANTED
    }
}
