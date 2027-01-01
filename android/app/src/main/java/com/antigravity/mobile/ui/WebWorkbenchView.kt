package com.antigravity.mobile.ui

import android.annotation.SuppressLint
import android.app.DownloadManager
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Color as AndroidColor
import android.net.ConnectivityManager
import android.net.Network
import android.net.Uri
import android.net.http.SslError
import android.os.Build
import android.os.Environment
import android.os.Handler
import android.os.Looper
import android.os.Message
import android.provider.MediaStore
import android.util.Base64
import android.view.View
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.DownloadListener
import android.webkit.JavascriptInterface
import android.webkit.JsPromptResult
import android.webkit.JsResult
import android.webkit.PermissionRequest
import android.webkit.SslErrorHandler
import android.webkit.URLUtil
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import androidx.activity.compose.BackHandler
import androidx.browser.customtabs.CustomTabsIntent
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.displayCutout
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.WifiOff
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import com.antigravity.mobile.BuildConfig
import com.antigravity.mobile.data.EndpointFailoverTracker
import com.antigravity.mobile.data.PairingLinkParser
import java.io.File
import java.io.FileOutputStream
import java.net.URI

data class AndroidWebThemeUpdate(
    val isDark: Boolean,
    val backgroundColor: Color?
)

@SuppressLint("SetJavaScriptEnabled")
@Composable
fun WebWorkbenchView(
    launchUrl: String,
    reloadNonce: Long,
    allowedHosts: Set<String>,
    fallbackEndpoint: String?,
    activeProfileId: String? = null,
    manualRoundNonce: Long = 0L,
    candidateEndpoints: List<String> = emptyList(),
    onAutoFailoverEndpoint: ((String) -> Unit)? = null,
    onThemeChanged: (AndroidWebThemeUpdate) -> Unit,
    onFullscreenChanged: (Boolean) -> Unit,
    onOpenHostManager: () -> Unit,
    onStartOidcLogin: (String) -> Unit,
    verifiedGatewayId: String?,
    onAuthSessionChanged: (String, String?, String?, String?, Boolean) -> Unit,
    onCascadeNavAck: (String) -> Unit = {},
    onSwitchEndpoint: (String) -> Unit,
    onReloadRequested: () -> Unit,
    onRequestFileChooser: (ValueCallback<Array<Uri>>, WebChromeClient.FileChooserParams) -> Unit,
    onRequestMediaPermission: (PermissionRequest) -> Unit,
    onWebViewReady: (WebView?) -> Unit,
    onPageLoaded: (WebView, String?) -> Unit = { _, _ -> },
    onExitApp: () -> Unit
) {
    val context = LocalContext.current
    val mainHandler = remember { Handler(Looper.getMainLooper()) }
    val failoverTracker = remember { EndpointFailoverTracker() }

    val latestLaunchUrl by rememberUpdatedState(launchUrl)
    val latestAllowedHosts by rememberUpdatedState(allowedHosts)
    val latestFallback by rememberUpdatedState(fallbackEndpoint)
    val latestCandidates by rememberUpdatedState(candidateEndpoints)
    val latestOnAutoFailover by rememberUpdatedState(onAutoFailoverEndpoint ?: onSwitchEndpoint)
    val latestOnThemeChanged by rememberUpdatedState(onThemeChanged)
    val latestOnFullscreenChanged by rememberUpdatedState(onFullscreenChanged)
    val latestOnOpenHostManager by rememberUpdatedState(onOpenHostManager)
    val latestOnStartOidcLogin by rememberUpdatedState(onStartOidcLogin)
    val latestGatewayId by rememberUpdatedState(verifiedGatewayId)
    val latestOnAuthSessionChanged by rememberUpdatedState(onAuthSessionChanged)
    val latestOnCascadeNavAck by rememberUpdatedState(onCascadeNavAck)
    val latestOnSwitchEndpoint by rememberUpdatedState(onSwitchEndpoint)
    val latestOnReloadRequested by rememberUpdatedState(onReloadRequested)
    val latestOnRequestFileChooser by rememberUpdatedState(onRequestFileChooser)
    val latestOnRequestMediaPermission by rememberUpdatedState(onRequestMediaPermission)
    val latestOnPageLoaded by rememberUpdatedState(onPageLoaded)

    var webViewRef by remember { mutableStateOf<WebView?>(null) }
    var customFullscreenView by remember { mutableStateOf<View?>(null) }
    var customFullscreenCallback by remember { mutableStateOf<WebChromeClient.CustomViewCallback?>(null) }
    var lastLoadedKey by remember { mutableStateOf<Pair<String, Long>?>(null) }
    var progress by remember { mutableIntStateOf(0) }
    var isLoading by remember { mutableStateOf(true) }
    var loadError by remember { mutableStateOf<String?>(null) }
    var currentNavFailed by remember { mutableStateOf(false) }
    var activeToast by remember { mutableStateOf<NativeFloatingToastData?>(null) }
    val latestShowToast by rememberUpdatedState<(String, Boolean) -> Unit> { msg, isErr ->
        activeToast = NativeFloatingToastData(message = msg, isError = isErr)
    }

    fun exitVideoFullscreen() {
        val cb = customFullscreenCallback
        customFullscreenView = null
        customFullscreenCallback = null
        runCatching { cb?.onCustomViewHidden() }
        latestOnFullscreenChanged(false)
    }

    DisposableEffect(context) {
        val cm = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
        val callback = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                mainHandler.post {
                    if (loadError != null) {
                        failoverTracker.onNetworkRestored(latestLaunchUrl)
                        currentNavFailed = false
                        loadError = null
                        latestOnReloadRequested()
                    }
                }
            }
        }
        runCatching { cm?.registerDefaultNetworkCallback(callback) }
        onDispose {
            runCatching { cm?.unregisterNetworkCallback(callback) }
            exitVideoFullscreen()
            onWebViewReady(null)
            com.antigravity.mobile.AppSelfUpdater.setStateListener(null)
        }
    }

    BackHandler {
        if (customFullscreenView != null) {
            exitVideoFullscreen()
            return@BackHandler
        }
        val wv = webViewRef
        if (wv == null) {
            onExitApp()
            return@BackHandler
        }
        wv.evaluateJavascript(
            "(function(){try{return !!(window.__agyHandleBack && window.__agyHandleBack());}catch(_){return false;}})()"
        ) { result ->
            if (result == "true") {
                return@evaluateJavascript
            }
            if (wv.canGoBack()) {
                wv.goBack()
            } else {
                onExitApp()
            }
        }
    }

    Box(modifier = Modifier.fillMaxSize()) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .windowInsetsPadding(WindowInsets.systemBars.union(WindowInsets.displayCutout).union(WindowInsets.ime))
        ) {
            key(activeProfileId, reloadNonce) {
                AndroidView(
                    modifier = Modifier.fillMaxSize(),
                    factory = { ctx ->
                        if (BuildConfig.DEBUG) {
                            WebView.setWebContentsDebuggingEnabled(true)
                        }

                        WebView(ctx).apply {
                            layoutParams = ViewGroup.LayoutParams(
                                ViewGroup.LayoutParams.MATCH_PARENT,
                                ViewGroup.LayoutParams.MATCH_PARENT
                            )
                            setBackgroundColor(AndroidColor.TRANSPARENT)

                            settings.apply {
                                javaScriptEnabled = true
                                domStorageEnabled = true
                                mediaPlaybackRequiresUserGesture = false
                                allowFileAccess = true
                                allowContentAccess = true
                                mixedContentMode = WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE
                                javaScriptCanOpenWindowsAutomatically = true
                                setSupportMultipleWindows(true)
                                useWideViewPort = true
                                loadWithOverviewMode = true
                                builtInZoomControls = false
                                displayZoomControls = false
                                cacheMode = WebSettings.LOAD_DEFAULT
                                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                                    isAlgorithmicDarkeningAllowed = false
                                } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                                    @Suppress("DEPRECATION")
                                    forceDark = WebSettings.FORCE_DARK_OFF
                                }
                            }

                            val cookieManager = CookieManager.getInstance()
                            cookieManager.setAcceptCookie(true)
                            cookieManager.setAcceptThirdPartyCookies(this, true)

                            val webViewSelf = this
                            failoverTracker.syncNavigation(activeProfileId, launchUrl, manualRoundNonce)
                            val sequence = failoverTracker.currentNavigationSeq
                            fun currentNavigation() =
                                webViewRef === webViewSelf && sequence == failoverTracker.currentNavigationSeq
                            com.antigravity.mobile.AppSelfUpdater.setStateListener { stateJson ->
                                runCatching {
                                    webViewSelf.evaluateJavascript(
                                        "window.__AGY_ANDROID_UPDATE_EVENT__ && window.__AGY_ANDROID_UPDATE_EVENT__($stateJson);",
                                        null
                                    )
                                }
                            }

                            addJavascriptInterface(
                                AgyNativeBridge(
                                    context = ctx.applicationContext,
                                    mainHandler = mainHandler,
                                    webViewUrlProvider = { webViewSelf.url ?: launchUrl },
                                    onTheme = { isDark, bgHex ->
                                        val parsedColor = bgHex?.let {
                                            runCatching { Color(AndroidColor.parseColor(it)) }.getOrNull()
                                        }
                                        latestOnThemeChanged(AndroidWebThemeUpdate(isDark, parsedColor))
                                    },
                                    onOpenHosts = { latestOnOpenHostManager() },
                                    onStartOidc = { startUrl ->
                                        if (currentNavigation()) {
                                            latestOnStartOidcLogin(startUrl)
                                        }
                                    },
                                    onAuthSession = { origin, gatewayId, gatewayName, username, authenticated ->
                                        val pageOrigin = EndpointFailoverTracker.extractOriginBaseUrl(webViewSelf.url)
                                        if (currentNavigation() && pageOrigin != null &&
                                            (origin.isNullOrBlank() || pageOrigin.equals(origin, ignoreCase = true))
                                        ) {
                                            latestOnAuthSessionChanged(pageOrigin, gatewayId, gatewayName, username, authenticated)
                                        }
                                    },
                                    verifiedGateway = {
                                        val origin = EndpointFailoverTracker.extractOriginBaseUrl(webViewSelf.url)
                                        latestGatewayId.takeIf {
                                            currentNavigation() && origin != null &&
                                                origin.equals(EndpointFailoverTracker.extractOriginBaseUrl(latestLaunchUrl), ignoreCase = true)
                                        }
                                    },
                                    onCascadeAck = { eid -> if (currentNavigation()) latestOnCascadeNavAck(eid) },
                                    onToast = { msg, isErr -> latestShowToast(msg, isErr) }
                                ),
                                "AgyNative"
                            )

                            setDownloadListener(DownloadListener { url, userAgent, contentDisposition, mimeType, _ ->
                                if (url.startsWith("blob:", ignoreCase = true)) {
                                    val suggested = URLUtil.guessFileName(url, contentDisposition, mimeType)
                                    evaluateJavascript(buildBlobDownloadScript(url, suggested, mimeType ?: "application/octet-stream"), null)
                                    return@DownloadListener
                                }
                                if (url.startsWith("http://", ignoreCase = true) || url.startsWith("https://", ignoreCase = true)) {
                                    enqueueSystemDownload(ctx, url, userAgent, contentDisposition, mimeType) { msg, isErr ->
                                        latestShowToast(msg, isErr)
                                    }
                                }
                            })

                            webChromeClient = object : WebChromeClient() {
                                override fun onJsAlert(view: WebView, url: String?, message: String?, result: JsResult): Boolean {
                                    latestShowToast(message.orEmpty(), true)
                                    result.confirm()
                                    return true
                                }

                                override fun onJsConfirm(view: WebView, url: String?, message: String?, result: JsResult): Boolean {
                                    latestShowToast(message.orEmpty(), true)
                                    result.cancel()
                                    return true
                                }

                                override fun onJsPrompt(view: WebView, url: String?, message: String?, defaultValue: String?, result: JsPromptResult): Boolean {
                                    latestShowToast(message.orEmpty(), true)
                                    result.cancel()
                                    return true
                                }

                                override fun onProgressChanged(view: WebView?, newProgress: Int) {
                                    progress = newProgress
                                }

                                override fun onShowCustomView(view: View?, callback: CustomViewCallback?) {
                                    if (view == null) {
                                        callback?.onCustomViewHidden()
                                        return
                                    }
                                    if (customFullscreenView != null) {
                                        runCatching { customFullscreenCallback?.onCustomViewHidden() }
                                    }
                                    customFullscreenView = view
                                    customFullscreenCallback = callback
                                    latestOnFullscreenChanged(true)
                                }

                                override fun onHideCustomView() {
                                    exitVideoFullscreen()
                                }

                                override fun onShowFileChooser(
                                    webView: WebView?,
                                    filePathCallback: ValueCallback<Array<Uri>>,
                                    fileChooserParams: FileChooserParams
                                ): Boolean {
                                    latestOnRequestFileChooser(filePathCallback, fileChooserParams)
                                    return true
                                }

                                override fun onPermissionRequest(request: PermissionRequest) {
                                    mainHandler.post {
                                        latestOnRequestMediaPermission(request)
                                    }
                                }

                                override fun onCreateWindow(
                                    view: WebView?,
                                    isDialog: Boolean,
                                    isUserGesture: Boolean,
                                    resultMsg: Message?
                                ): Boolean {
                                    val transport = resultMsg?.obj as? WebView.WebViewTransport ?: return false
                                    val tempWebView = WebView(ctx)
                                    tempWebView.webViewClient = object : WebViewClient() {
                                        override fun shouldOverrideUrlLoading(
                                            popup: WebView?,
                                            request: WebResourceRequest?
                                        ): Boolean {
                                            val target = request?.url ?: return true
                                            if (isInAppUrl(target.toString(), latestAllowedHosts, launchUrl)) {
                                                view?.loadUrl(target.toString())
                                            } else {
                                                openExternalUrl(ctx, target)
                                            }
                                            popup?.destroy()
                                            return true
                                        }
                                    }
                                    transport.webView = tempWebView
                                    resultMsg.sendToTarget()
                                    return true
                                }
                            }

                            webViewClient = object : WebViewClient() {
                                override fun shouldOverrideUrlLoading(
                                    view: WebView?,
                                    request: WebResourceRequest?
                                ): Boolean {
                                    val target = request?.url ?: return false
                                    val scheme = target.scheme?.lowercase().orEmpty()
                                    if (scheme == "about" || scheme == "blob" || scheme == "data" || scheme == "javascript") {
                                        return false
                                    }
                                    if (scheme != "http" && scheme != "https") {
                                        runCatching {
                                            ctx.startActivity(Intent(Intent.ACTION_VIEW, target).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                                        }
                                        return true
                                    }
                                    if (isInAppUrl(target.toString(), latestAllowedHosts, launchUrl)) {
                                        return false
                                    }
                                    openExternalUrl(ctx, target)
                                    return true
                                }

                                override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
                                    if (!currentNavigation()) return
                                    if (url.isNullOrBlank() || failoverTracker.isCurrentNavigationUrl(url, latestAllowedHosts, sequence)) {
                                        currentNavFailed = false
                                        loadError = null
                                    }
                                    isLoading = true
                                    injectAndroidNativeBridge(view, url, latestLaunchUrl)
                                }

                                override fun onPageFinished(view: WebView?, url: String?) {
                                    if (!currentNavigation()) return
                                    val candidateUrl = url ?: latestLaunchUrl
                                    if (currentNavFailed || loadError != null) {
                                        isLoading = false
                                        return
                                    }
                                    if (!failoverTracker.onMainFrameLoadSucceeded(candidateUrl, latestAllowedHosts, sequence)) {
                                        return
                                    }
                                    isLoading = false
                                    progress = 100
                                    CookieManager.getInstance().flush()
                                    injectAndroidNativeBridge(view, url, latestLaunchUrl)
                                    view?.evaluateJavascript(
                                        "window.__AGY_SYNC_NATIVE_AUTH__ && window.__AGY_SYNC_NATIVE_AUTH__();",
                                        null
                                    )
                                    if (view != null) {
                                        latestOnPageLoaded(view, url)
                                    }
                                    val httpPrefix = "http:" + "//"
                                    val httpsPrefix = "https:" + "//"
                                    if (!url.isNullOrBlank() && (url.startsWith(httpPrefix) || url.startsWith(httpsPrefix))) {
                                        com.antigravity.mobile.GatewayNotificationService.syncStart(
                                            context.applicationContext,
                                            url
                                        )
                                    }
                                }

                                override fun onReceivedError(
                                    view: WebView?,
                                    request: WebResourceRequest?,
                                    error: WebResourceError?
                                ) {
                                    if (!currentNavigation() || request?.isForMainFrame != true) return
                                    val failedUrl = request.url?.toString()?.takeIf { it.isNotBlank() } ?: latestLaunchUrl
                                    if (!failoverTracker.isCurrentNavigationUrl(failedUrl, latestAllowedHosts, sequence)) {
                                        return
                                    }
                                    currentNavFailed = true
                                    val candidates = latestCandidates.ifEmpty {
                                        listOfNotNull(latestLaunchUrl, latestFallback)
                                    }
                                    val nextEndpoint = failoverTracker.onMainFrameError(failedUrl, candidates, sequence)
                                    if (!nextEndpoint.isNullOrBlank()) {
                                        latestOnAutoFailover(nextEndpoint)
                                    } else {
                                        isLoading = false
                                        loadError = error?.description?.toString()?.takeIf { it.isNotBlank() }
                                            ?: "所有候选网关地址均无法连接，请检查网络或桌面端网关后重试"
                                        latestShowToast(loadError.orEmpty(), true)
                                    }
                                }

                                @SuppressLint("WebViewClientOnReceivedSslError")
                                override fun onReceivedSslError(
                                    view: WebView?,
                                    handler: SslErrorHandler?,
                                    error: SslError?
                                ) {
                                    val host = runCatching { URI(error?.url ?: "").host }.getOrNull()
                                    if (PairingLinkParser.isPrivateOrLocalHost(host)) {
                                        handler?.proceed()
                                    } else {
                                        handler?.cancel()
                                    }
                                }
                            }

                            webViewRef = this
                            onWebViewReady(this)
                        }
                    },
                    update = { webView ->
                        val targetKey = launchUrl to reloadNonce
                        if (lastLoadedKey != targetKey) {
                            currentNavFailed = false
                            lastLoadedKey = targetKey
                            loadError = null
                            isLoading = true
                            webView.loadUrl(launchUrl)
                        }
                    },
                    onRelease = { old ->
                        if (webViewRef === old) {
                            webViewRef = null
                            onWebViewReady(null)
                            com.antigravity.mobile.AppSelfUpdater.setStateListener(null)
                        }
                        old.stopLoading()
                        old.removeJavascriptInterface("AgyNative")
                        old.destroy()
                    }
                )
            }

            if (isLoading && progress in 1..97) {
                LinearProgressIndicator(
                    progress = { (progress / 100f).coerceIn(0.08f, 1f) },
                    color = MaterialTheme.colorScheme.secondary,
                    trackColor = Color.Transparent,
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(2.dp)
                        .align(Alignment.TopCenter)
                )
            }

            if (loadError != null) {
                OfflineRecoveryOverlay(
                    url = EndpointFailoverTracker.extractOriginBaseUrl(launchUrl).orEmpty(),
                    fallbackEndpoint = fallbackEndpoint,
                    onRetry = {
                        failoverTracker.onManualRetry(launchUrl)
                        currentNavFailed = false
                        loadError = null
                        onReloadRequested()
                    },
                    onSwitchFallback = { fb ->
                        currentNavFailed = false
                        loadError = null
                        onSwitchEndpoint(fb)
                    },
                    onOpenHosts = onOpenHostManager
                )
            }
        }

        val fsView = customFullscreenView
        if (fsView != null) {
            AndroidView(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color.Black),
                factory = { ctx ->
                    FrameLayout(ctx).apply {
                        setBackgroundColor(AndroidColor.BLACK)
                        layoutParams = ViewGroup.LayoutParams(
                            ViewGroup.LayoutParams.MATCH_PARENT,
                            ViewGroup.LayoutParams.MATCH_PARENT
                        )
                    }
                },
                update = { container ->
                    if (fsView.parent !== container) {
                        (fsView.parent as? ViewGroup)?.removeView(fsView)
                        container.removeAllViews()
                        container.addView(
                            fsView,
                            FrameLayout.LayoutParams(
                                ViewGroup.LayoutParams.MATCH_PARENT,
                                ViewGroup.LayoutParams.MATCH_PARENT
                            )
                        )
                    }
                }
            )
        }

        NativeTopFloatingToastHost(
            toast = activeToast,
            onDismiss = { activeToast = null },
            modifier = Modifier.align(Alignment.TopCenter).windowInsetsPadding(WindowInsets.systemBars)
        )
    }
}

@Composable
private fun OfflineRecoveryOverlay(
    url: String,
    fallbackEndpoint: String?,
    onRetry: () -> Unit,
    onSwitchFallback: (String) -> Unit,
    onOpenHosts: () -> Unit
) {
    val colors = MaterialTheme.colorScheme
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(colors.background.copy(alpha = 0.96f))
            .padding(24.dp),
        contentAlignment = Alignment.Center
    ) {
        Surface(
            shape = RoundedCornerShape(18.dp),
            color = colors.surface,
            border = BorderStroke(1.dp, colors.outline),
            modifier = Modifier.widthIn(max = 360.dp)
        ) {
            Column(
                modifier = Modifier.padding(24.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.WifiOff,
                    contentDescription = null,
                    tint = colors.onSurfaceVariant,
                    modifier = Modifier.size(32.dp)
                )
                Text(
                    text = "无法连接到桌面网关",
                    fontSize = 17.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.onSurface
                )
                Text(
                    text = url,
                    fontSize = 12.sp,
                    fontFamily = FontFamily.Monospace,
                    color = colors.onSurfaceVariant,
                    textAlign = TextAlign.Center
                )
                Spacer(Modifier.height(4.dp))
                Button(
                    onClick = onRetry,
                    shape = RoundedCornerShape(10.dp),
                    colors = ButtonDefaults.buttonColors(
                        containerColor = colors.secondary,
                        contentColor = Color.White
                    ),
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(44.dp)
                ) {
                    Text("重新连接", fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                }
                if (!fallbackEndpoint.isNullOrBlank()) {
                    OutlinedButton(
                        onClick = { onSwitchFallback(fallbackEndpoint) },
                        shape = RoundedCornerShape(10.dp),
                        border = BorderStroke(1.dp, colors.outline),
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(42.dp)
                    ) {
                        Text("切换备用地址", fontSize = 14.sp, color = colors.onSurface)
                    }
                }
                TextButton(onClick = onOpenHosts) {
                    Text("切换主机 / 管理网关", fontSize = 13.sp, color = colors.onSurfaceVariant)
                }
            }
        }
    }
}

private class AgyNativeBridge(
    private val context: Context,
    private val mainHandler: Handler,
    private val webViewUrlProvider: () -> String,
    private val onTheme: (Boolean, String?) -> Unit,
    private val onOpenHosts: () -> Unit,
    private val onStartOidc: (String) -> Unit,
    private val onAuthSession: (String?, String?, String?, String?, Boolean) -> Unit,
    private val verifiedGateway: () -> String?,
    private val onCascadeAck: (String) -> Unit = {},
    private val onToast: (String, Boolean) -> Unit = { _, _ -> }
) {
    @JavascriptInterface
    fun onThemeChanged(isDark: Boolean, bgHex: String?) {
        mainHandler.post { onTheme(isDark, bgHex) }
    }

    @JavascriptInterface
    fun openHostManager() {
        mainHandler.post { onOpenHosts() }
    }

    @JavascriptInterface
    fun startOidcLogin(startUrl: String?) {
        val clean = startUrl?.trim().orEmpty()
        if (clean.isEmpty()) return
        mainHandler.post { onStartOidc(clean) }
    }

    @JavascriptInterface
    fun onAuthSession(
        origin: String?,
        gatewayId: String?,
        gatewayName: String?,
        username: String?,
        authenticated: Boolean
    ) {
        mainHandler.post {
            onAuthSession(origin, gatewayId, gatewayName, username, authenticated)
        }
    }

    @JavascriptInterface
    fun onCascadeNavAck(eventId: String?) {
        val clean = eventId?.trim().orEmpty()
        if (clean.isNotEmpty()) {
            mainHandler.post { onCascadeAck(clean) }
        }
    }

    @JavascriptInterface
    fun showNotification(
        title: String?, body: String?, kind: String?, cascadeId: String?,
        gatewayId: String?, nodeId: String?, eventId: String?
    ) {
        mainHandler.post {
            val gateway = verifiedGateway() ?: return@post
            if (nodeId.isNullOrBlank() || gateway != gatewayId) return@post
            com.antigravity.mobile.GatewayNotificationService.showTaskNotification(
                context = context.applicationContext,
                title = title.orEmpty(),
                body = body.orEmpty(),
                kind = kind ?: "done",
                cascadeId = cascadeId.orEmpty(),
                gatewayId = gateway,
                nodeId = nodeId,
                eventId = eventId.orEmpty()
            )
        }
    }

    @JavascriptInterface
    fun startAppUpdate(primaryUrl: String?, fallbackUrlsJson: String?, expectedSha256: String?, versionLabel: String?) {
        mainHandler.post {
            val baseUrl = runCatching { webViewUrlProvider() }.getOrDefault("")
            val resolvedPrimary = resolveUrlAgainstBase(primaryUrl, baseUrl)
            val cookieHeader = resolvedPrimary?.let { CookieManager.getInstance().getCookie(it) }
                ?: baseUrl.takeIf { it.isNotBlank() }?.let { CookieManager.getInstance().getCookie(it) }
            com.antigravity.mobile.AppSelfUpdater.startUpdate(
                context = context.applicationContext,
                primaryUrl = resolvedPrimary,
                fallbackUrlsJson = fallbackUrlsJson,
                cookieHeader = cookieHeader,
                expectedSha256 = expectedSha256,
                versionLabel = versionLabel
            )
        }
    }

    @JavascriptInterface
    fun getAppUpdateState(): String {
        return com.antigravity.mobile.AppSelfUpdater.getCurrentStateJson()
    }

    private fun resolveUrlAgainstBase(raw: String?, baseUrl: String): String? {
        val trimmed = raw?.trim().orEmpty()
        if (trimmed.isEmpty()) return null
        if (trimmed.startsWith("http://") || trimmed.startsWith("https://")) return trimmed
        return runCatching { URI(baseUrl).resolve(trimmed).toString() }.getOrNull()
    }

    @JavascriptInterface
    fun saveBlobDownload(filename: String?, mimeType: String?, base64Data: String?) {
        val raw = base64Data?.takeIf { it.isNotBlank() } ?: return
        val cleanName = (filename?.substringAfterLast('/')?.takeIf { it.isNotBlank() } ?: "ange-download.bin")
            .replace(Regex("[^A-Za-z0-9._\\-\\u4e00-\\u9fa5]"), "_")
        val resolvedMime = mimeType?.takeIf { it.isNotBlank() } ?: "application/octet-stream"

        Thread {
            val saved = runCatching {
                val payload = raw.substringAfter("base64,", raw)
                val bytes = Base64.decode(payload, Base64.DEFAULT)
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    val values = ContentValues().apply {
                        put(MediaStore.Downloads.DISPLAY_NAME, cleanName)
                        put(MediaStore.Downloads.MIME_TYPE, resolvedMime)
                        put(MediaStore.Downloads.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS + "/AnGe-Gravity")
                    }
                    val resolver = context.contentResolver
                    val uri = resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
                        ?: error("MediaStore insert failed")
                    resolver.openOutputStream(uri)?.use { it.write(bytes) }
                } else {
                    @Suppress("DEPRECATION")
                    val dir = File(Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS), "AnGe-Gravity")
                    dir.mkdirs()
                    FileOutputStream(File(dir, cleanName)).use { it.write(bytes) }
                }
                true
            }.getOrDefault(false)

            mainHandler.post {
                val msg = if (saved) "已保存到下载目录：$cleanName" else "保存文件失败"
                onToast(msg, !saved)
            }
        }.start()
    }
}

private fun isInAppUrl(targetUrl: String, allowedHosts: Set<String>, launchUrl: String): Boolean {
    val host = runCatching { PairingLinkParser.normalizeHostKey(URI(targetUrl).host) }.getOrNull() ?: return false
    if (host in allowedHosts) return true
    val launchHost = runCatching { PairingLinkParser.normalizeHostKey(URI(launchUrl).host) }.getOrNull()
    if (launchHost != null && launchHost == host) return true
    return PairingLinkParser.isPrivateOrLocalHost(host)
}

private fun openExternalUrl(context: Context, uri: Uri) {
    runCatching {
        val customTabs = CustomTabsIntent.Builder().setShowTitle(true).build()
        customTabs.launchUrl(context, uri)
    }.onFailure {
        runCatching {
            context.startActivity(Intent(Intent.ACTION_VIEW, uri).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        }
    }
}

private fun enqueueSystemDownload(
    context: Context,
    url: String,
    userAgent: String?,
    contentDisposition: String?,
    mimeType: String?,
    onToast: (String, Boolean) -> Unit = { _, _ -> }
) {
    runCatching {
        val filename = URLUtil.guessFileName(url, contentDisposition, mimeType)
        val req = DownloadManager.Request(Uri.parse(url)).apply {
            setMimeType(mimeType)
            CookieManager.getInstance().getCookie(url)?.takeIf { it.isNotBlank() }?.let {
                addRequestHeader("Cookie", it)
            }
            userAgent?.takeIf { it.isNotBlank() }?.let {
                addRequestHeader("User-Agent", it)
            }
            setTitle(filename)
            setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED)
            setDestinationInExternalPublicDir(Environment.DIRECTORY_DOWNLOADS, filename)
        }
        val dm = context.getSystemService(Context.DOWNLOAD_SERVICE) as? DownloadManager
        dm?.enqueue(req)
        onToast("开始下载：$filename", false)
    }.onFailure {
        onToast("下载失败", true)
    }
}

private fun buildBlobDownloadScript(blobUrl: String, filename: String, mimeType: String): String {
    val escapedUrl = blobUrl.replace("\\", "\\\\").replace("'", "\\'")
    val escapedName = filename.replace("\\", "\\\\").replace("'", "\\'")
    val escapedMime = mimeType.replace("\\", "\\\\").replace("'", "\\'")
    return """
        (function(){
          try {
            fetch('$escapedUrl').then(function(r){ return r.blob(); }).then(function(blob){
              var reader = new FileReader();
              reader.onloadend = function(){
                if (window.AgyNative && window.AgyNative.saveBlobDownload) {
                  window.AgyNative.saveBlobDownload('$escapedName', blob.type || '$escapedMime', reader.result || '');
                }
              };
              reader.readAsDataURL(blob);
            });
          } catch (_) {}
        })();
    """.trimIndent()
}

private fun injectAndroidNativeBridge(view: WebView?, navUrl: String?, launchUrl: String) {
    if (view == null) return
    val currentOrigin = EndpointFailoverTracker.extractOriginBaseUrl(navUrl) ?: return
    if (!currentOrigin.equals(EndpointFailoverTracker.extractOriginBaseUrl(launchUrl), ignoreCase = true)) return
    view.evaluateJavascript(ANDROID_NATIVE_BRIDGE_JS, null)
}

private val ANDROID_NATIVE_BRIDGE_JS = """
(function () {
  window.__AGY_NATIVE_APP__ = {
    platform: "android",
    version: "${BuildConfig.VERSION_NAME}",
    canSelfUpdate: ${BuildConfig.DISTRIBUTION_CHANNEL == "direct"},
    authMode: "accounts_v2"
  };
  window.__AGY_NATIVE_START_APP_UPDATE__ = function (opts) {
    try {
      if (!opts || typeof opts !== "object") return false;
      if (window.AgyNative && window.AgyNative.startAppUpdate) {
        window.AgyNative.startAppUpdate(
          String(opts.primaryUrl || ""),
          JSON.stringify(Array.isArray(opts.fallbackUrls) ? opts.fallbackUrls : []),
          String(opts.expectedSha256 || ""),
          String(opts.version || "")
        );
        return true;
      }
    } catch (_) {}
    return false;
  };
  window.__AGY_NATIVE_GET_APP_UPDATE_STATE__ = function () {
    try {
      if (window.AgyNative && window.AgyNative.getAppUpdateState) {
        return JSON.parse(window.AgyNative.getAppUpdateState() || "{}");
      }
    } catch (_) {}
    return null;
  };
  window.__AGY_NATIVE_OPEN_HOSTS__ = function () {
    try {
      if (window.AgyNative && window.AgyNative.openHostManager) {
        window.AgyNative.openHostManager();
      }
    } catch (_) {}
  };
  window.__AGY_NATIVE_NOTIFY__ = function (payload) {
    try {
      if (!payload || typeof payload !== "object") return;
      if (window.AgyNative && window.AgyNative.showNotification) {
        window.AgyNative.showNotification(
          String(payload.title || ""),
          String(payload.body || ""),
          String(payload.kind || "done"),
          String(payload.cascadeId || ""),
          String(payload.gatewayId || payload.gateway_id || payload.gw || ""),
          String(payload.nodeId || payload.sourceNodeId || payload.source_node_id || ""),
          String(payload.eventId || payload.event_id || "")
        );
      }
    } catch (_) {}
  };

  if (window.__AGY_ANDROID_BRIDGE_INSTALLED__) {
    if (typeof window.__AGY_ANDROID_BRIDGE_RESYNC__ === "function") {
      try { window.__AGY_ANDROID_BRIDGE_RESYNC__(); } catch (_) {}
    }
    return;
  }
  window.__AGY_ANDROID_BRIDGE_INSTALLED__ = true;

  function getCurrentOrigin() {
    try {
      var loc = window.location;
      if (loc && typeof loc.origin === "string" && loc.origin && loc.origin !== "null") {
        return loc.origin.replace(/\/+$/, "");
      }
    } catch (_) {}
    return "";
  }

  function syncNativeAuthSession() {
    try {
      if (typeof window.fetch !== "function") return;
      window.fetch("/api/v1/auth/status", { method: "GET", credentials: "same-origin" })
        .then(function (r) { return r && r.ok ? r.json() : null; })
        .then(function (st) {
          if (!st || typeof st !== "object") return;
          var gwId = String(st.gateway_id || "").trim();
          var gwName = String(st.gateway_name || "").trim();
          if (gwId) window.__AGY_GATEWAY_ID__ = gwId;
          var orig = getCurrentOrigin();
          if (!st.authenticated) {
            if (window.AgyNative && window.AgyNative.onAuthSession) {
              window.AgyNative.onAuthSession(orig, gwId, gwName, "", false);
            }
            return;
          }
          return window.fetch("/api/v1/auth/me", { method: "GET", credentials: "same-origin" })
            .then(function (r2) { return r2 && r2.ok ? r2.json() : null; })
            .then(function (me) {
              var u = me && me.user ? me.user : null;
              if (window.AgyNative && window.AgyNative.onAuthSession) {
                window.AgyNative.onAuthSession(
                  orig,
                  gwId,
                  gwName,
                  u ? String(u.username || "") : "",
                  Boolean(u)
                );
              }
            });
        })
        .catch(function () {});
    } catch (_) {}
  }

  window.__AGY_SYNC_NATIVE_AUTH__ = syncNativeAuthSession;

  function ensureAuthFetchHook() {
    try {
      var curFetch = window.fetch;
      if (typeof curFetch !== "function" || curFetch.__agyAuthHooked) return;
      var hookedFetch = function (resource) {
        var urlStr = typeof resource === "string" ? resource : ((resource && typeof resource.url === "string") ? resource.url : "");
        var isAuthMutation = /\/api\/v1\/auth\/(login|setup|mobile-exchange|logout)(?:[?#]|$)/.test(urlStr);
        var p = curFetch.apply(this, arguments);
        if (isAuthMutation && p && typeof p.then === "function") {
          return p.then(function (resp) {
            if (resp && resp.ok) {
              setTimeout(syncNativeAuthSession, 120);
            }
            return resp;
          });
        }
        return p;
      };
      hookedFetch.__agyAuthHooked = true;
      window.fetch = hookedFetch;
    } catch (_) {}
  }

  ensureAuthFetchHook();

  function parseRGB(str) {
    if (!str || typeof str !== "string") return null;
    var m = str.match(/rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)(?:\s*,\s*([\d.]+))?\s*\)/i);
    if (!m) return null;
    if (m[4] !== undefined && parseFloat(m[4]) === 0) return null;
    return [parseInt(m[1], 10), parseInt(m[2], 10), parseInt(m[3], 10)];
  }

  function toHex(rgb) {
    return "#" + rgb.map(function (c) {
      var h = Math.max(0, Math.min(255, c)).toString(16);
      return h.length < 2 ? "0" + h : h;
    }).join("");
  }

  var THEME_ATTRS = ["class", "style", "data-theme", "data-color-mode", "data-mgy-theme", "data-agy-theme"];
  var lastThemeKey = "";

  function readExplicitThemeAttr(el) {
    if (!el || typeof el.getAttribute !== "function") return "";
    return String(
      el.getAttribute("data-theme") ||
      el.getAttribute("data-color-mode") ||
      el.getAttribute("data-mgy-theme") ||
      el.getAttribute("data-agy-theme") ||
      ""
    );
  }

  function reportTheme() {
    try {
      var root = document.documentElement;
      var body = document.body;
      var bgRGB = (body && parseRGB(getComputedStyle(body).backgroundColor))
        || (root && parseRGB(getComputedStyle(root).backgroundColor));
      var isDark = false;
      var bgHex = "";
      if (body && body.classList && typeof body.classList.contains === "function" && body.classList.contains("theme-light")) {
        isDark = false;
        bgHex = bgRGB ? toHex(bgRGB) : "#fafafa";
      } else if (body && body.classList && typeof body.classList.contains === "function" && body.classList.contains("theme-dark")) {
        isDark = true;
        bgHex = bgRGB ? toHex(bgRGB) : "#131c2e";
      } else if (bgRGB) {
        var lum = (0.2126 * bgRGB[0] + 0.7152 * bgRGB[1] + 0.0722 * bgRGB[2]) / 255;
        isDark = lum < 0.45;
        bgHex = toHex(bgRGB);
      } else {
        var dt = readExplicitThemeAttr(body)
          || readExplicitThemeAttr(root)
          || (root && root.className)
          || (body && body.className)
          || "";
        if (/dark/i.test(dt)) isDark = true;
        else if (/light/i.test(dt)) isDark = false;
        else if (window.matchMedia) isDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
        bgHex = isDark ? "#0b0c0e" : "#fafafa";
      }
      var key = (isDark ? "1" : "0") + ":" + bgHex;
      if (key === lastThemeKey) return;
      lastThemeKey = key;
      if (window.AgyNative && window.AgyNative.onThemeChanged) {
        window.AgyNative.onThemeChanged(isDark, bgHex);
      }
    } catch (_) {}
  }

  var themeSyncQueued = false;
  function scheduleReportTheme() {
    if (themeSyncQueued) return;
    themeSyncQueued = true;
    var flush = function () {
      themeSyncQueued = false;
      reportTheme();
    };
    if (typeof window.requestAnimationFrame === "function") {
      window.requestAnimationFrame(flush);
    } else {
      setTimeout(flush, 16);
    }
  }

  var themeObs = null;
  var docRootObs = null;
  var observedRootEl = null;
  var observedBodyEl = null;

  function observeThemeRoots() {
    if (!themeObs) return;
    try {
      var curRoot = document.documentElement || null;
      var curBody = (document.body && document.body !== curRoot) ? document.body : null;
      if (curRoot === observedRootEl && curBody === observedBodyEl) return;
      themeObs.disconnect();
      observedRootEl = null;
      observedBodyEl = null;
      if (curRoot) {
        themeObs.observe(curRoot, {
          attributes: true,
          attributeFilter: THEME_ATTRS,
          subtree: false
        });
        observedRootEl = curRoot;
      }
      if (curBody) {
        themeObs.observe(curBody, {
          attributes: true,
          attributeFilter: THEME_ATTRS,
          subtree: false
        });
        observedBodyEl = curBody;
      }
    } catch (_) {}
  }

  function ensureDocumentRewriteHooks() {
    try {
      if (!docRootObs && typeof MutationObserver === "function" && document) {
        docRootObs = new MutationObserver(function () {
          var curRoot = document.documentElement || null;
          var curBody = (document.body && document.body !== curRoot) ? document.body : null;
          if (curRoot !== observedRootEl || curBody !== observedBodyEl) {
            observeThemeRoots();
            scheduleReportTheme();
          }
        });
        docRootObs.observe(document, {
          childList: true,
          subtree: false
        });
      }
    } catch (_) {}
    try {
      if (document && typeof document.close === "function" && !document.close.__agyThemeHooked) {
        var origClose = document.close;
        var hookedClose = function () {
          var res = origClose.apply(this, arguments);
          try {
            observeThemeRoots();
            scheduleReportTheme();
          } catch (_) {}
          return res;
        };
        hookedClose.__agyThemeHooked = true;
        document.close = hookedClose;
      }
    } catch (_) {}
  }

  function startObservers() {
    ensureAuthFetchHook();
    reportTheme();
    try {
      if (!themeObs) {
        themeObs = new MutationObserver(function () {
          scheduleReportTheme();
        });
      }
      observeThemeRoots();
      ensureDocumentRewriteHooks();
      if (!observedBodyEl && document.addEventListener) {
        document.addEventListener("DOMContentLoaded", function () {
          observeThemeRoots();
          scheduleReportTheme();
        }, { once: true });
      }
    } catch (_) {}
    try {
      if (window.matchMedia) {
        var mq = window.matchMedia("(prefers-color-scheme: dark)");
        if (mq.addEventListener) mq.addEventListener("change", scheduleReportTheme);
      }
    } catch (_) {}
  }

  window.__AGY_ANDROID_BRIDGE_RESYNC__ = function () {
    ensureAuthFetchHook();
    observeThemeRoots();
    ensureDocumentRewriteHooks();
    scheduleReportTheme();
  };

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", startObservers, { once: true });
  } else {
    startObservers();
  }
  if (typeof window.addEventListener === "function") {
    window.addEventListener("load", function () {
      ensureAuthFetchHook();
      observeThemeRoots();
      ensureDocumentRewriteHooks();
      scheduleReportTheme();
      syncNativeAuthSession();
    }, { once: true });
  }
})();
""".trimIndent()
