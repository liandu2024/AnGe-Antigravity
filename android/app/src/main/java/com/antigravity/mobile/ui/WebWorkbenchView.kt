package com.antigravity.mobile.ui

import android.annotation.SuppressLint
import android.app.DownloadManager
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Color as AndroidColor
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
import android.widget.FrameLayout
import android.webkit.CookieManager
import android.webkit.DownloadListener
import android.webkit.JavascriptInterface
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
import android.widget.Toast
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
    onThemeChanged: (AndroidWebThemeUpdate) -> Unit,
    onFullscreenChanged: (Boolean) -> Unit,
    onOpenHostManager: () -> Unit,
    onOpenQrScanner: () -> Unit,
    onPickQrPhoto: () -> Unit,
    onPairCodeConsumed: () -> Unit,
    onSwitchEndpoint: (String) -> Unit,
    onReloadRequested: () -> Unit,
    onRequestFileChooser: (ValueCallback<Array<Uri>>, WebChromeClient.FileChooserParams) -> Unit,
    onRequestMediaPermission: (PermissionRequest) -> Unit,
    onWebViewReady: (WebView?) -> Unit,
    onExitApp: () -> Unit
) {
    val context = LocalContext.current
    val mainHandler = remember { Handler(Looper.getMainLooper()) }

    val latestAllowedHosts by rememberUpdatedState(allowedHosts)
    val latestFallback by rememberUpdatedState(fallbackEndpoint)
    val latestOnThemeChanged by rememberUpdatedState(onThemeChanged)
    val latestOnFullscreenChanged by rememberUpdatedState(onFullscreenChanged)
    val latestOnOpenHostManager by rememberUpdatedState(onOpenHostManager)
    val latestOnOpenQrScanner by rememberUpdatedState(onOpenQrScanner)
    val latestOnPickQrPhoto by rememberUpdatedState(onPickQrPhoto)
    val latestOnPairCodeConsumed by rememberUpdatedState(onPairCodeConsumed)
    val latestOnSwitchEndpoint by rememberUpdatedState(onSwitchEndpoint)
    val latestOnRequestFileChooser by rememberUpdatedState(onRequestFileChooser)
    val latestOnRequestMediaPermission by rememberUpdatedState(onRequestMediaPermission)

    var webViewRef by remember { mutableStateOf<WebView?>(null) }
    var customFullscreenView by remember { mutableStateOf<View?>(null) }
    var customFullscreenCallback by remember { mutableStateOf<WebChromeClient.CustomViewCallback?>(null) }
    var lastLoadedKey by remember { mutableStateOf<Pair<String, Long>?>(null) }
    var progress by remember { mutableIntStateOf(0) }
    var isLoading by remember { mutableStateOf(true) }
    var loadError by remember { mutableStateOf<String?>(null) }
    var didAutoFailover by remember { mutableStateOf(false) }

    fun exitVideoFullscreen() {
        val cb = customFullscreenCallback
        customFullscreenView = null
        customFullscreenCallback = null
        runCatching { cb?.onCustomViewHidden() }
        latestOnFullscreenChanged(false)
    }

    DisposableEffect(Unit) {
        onDispose {
            exitVideoFullscreen()
            onWebViewReady(null)
            webViewRef?.let { wv ->
                wv.stopLoading()
                wv.removeJavascriptInterface("AgyNative")
                wv.destroy()
            }
            webViewRef = null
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
                            onOpenQrScanner = { latestOnOpenQrScanner() },
                            onPickQrPhoto = { latestOnPickQrPhoto() },
                            onPairConsumed = { latestOnPairCodeConsumed() }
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
                            enqueueSystemDownload(ctx, url, userAgent, contentDisposition, mimeType)
                        }
                    })

                    webChromeClient = object : WebChromeClient() {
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
                            isLoading = true
                            loadError = null
                            view?.evaluateJavascript(ANDROID_NATIVE_BRIDGE_JS, null)
                        }

                        override fun onPageFinished(view: WebView?, url: String?) {
                            isLoading = false
                            progress = 100
                            CookieManager.getInstance().flush()
                            view?.evaluateJavascript(ANDROID_NATIVE_BRIDGE_JS, null)
                            if (!url.isNullOrBlank() && (url.startsWith("http://") || url.startsWith("https://"))) {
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
                            if (request?.isForMainFrame != true) return
                            val fallback = latestFallback
                            if (!didAutoFailover && !fallback.isNullOrBlank()) {
                                didAutoFailover = true
                                latestOnSwitchEndpoint(fallback)
                            } else {
                                isLoading = false
                                loadError = error?.description?.toString()?.takeIf { it.isNotBlank() }
                                    ?: "网络连接失败"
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
                    if (lastLoadedKey?.first != launchUrl) {
                        didAutoFailover = false
                    }
                    lastLoadedKey = targetKey
                    loadError = null
                    isLoading = true
                    webView.loadUrl(launchUrl)
                }
            },
            onRelease = {
                com.antigravity.mobile.AppSelfUpdater.setStateListener(null)
            }
        )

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
                url = launchUrl,
                error = loadError!!,
                fallbackEndpoint = fallbackEndpoint,
                onRetry = {
                    didAutoFailover = false
                    loadError = null
                    onReloadRequested()
                },
                onSwitchFallback = { fb ->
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
    }
}

@Composable
private fun OfflineRecoveryOverlay(
    url: String,
    error: String,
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
                Text(
                    text = error,
                    fontSize = 13.sp,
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
                    Text("切换主机 / 重新扫码", fontSize = 13.sp, color = colors.onSurfaceVariant)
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
    private val onOpenQrScanner: () -> Unit,
    private val onPickQrPhoto: () -> Unit,
    private val onPairConsumed: () -> Unit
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
    fun openQrScanner() {
        mainHandler.post { onOpenQrScanner() }
    }

    @JavascriptInterface
    fun openQrPhotoPicker() {
        mainHandler.post { onPickQrPhoto() }
    }

    @JavascriptInterface
    fun onPairCodeConsumed() {
        mainHandler.post { onPairConsumed() }
    }

    @JavascriptInterface
    fun showNotification(title: String?, body: String?, kind: String?, cascadeId: String?) {
        com.antigravity.mobile.GatewayNotificationService.showTaskNotification(
            context = context.applicationContext,
            title = title ?: "",
            body = body ?: "",
            kind = kind ?: "done",
            cascadeId = cascadeId ?: ""
        )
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
                Toast.makeText(context, msg, Toast.LENGTH_SHORT).show()
            }
        }.start()
    }
}

private fun isInAppUrl(targetUrl: String, allowedHosts: Set<String>, launchUrl: String): Boolean {
    val host = runCatching { URI(targetUrl).host?.lowercase() }.getOrNull() ?: return false
    if (host in allowedHosts) return true
    val launchHost = runCatching { URI(launchUrl).host?.lowercase() }.getOrNull()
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
    mimeType: String?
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
        Toast.makeText(context, "开始下载：$filename", Toast.LENGTH_SHORT).show()
    }.onFailure {
        Toast.makeText(context, "下载失败", Toast.LENGTH_SHORT).show()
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

private val ANDROID_NATIVE_BRIDGE_JS = """
(function () {
  window.__AGY_NATIVE_APP__ = { platform: "android", version: "${BuildConfig.VERSION_NAME}", canSelfUpdate: ${BuildConfig.DISTRIBUTION_CHANNEL == "direct"} };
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
  window.__AGY_NATIVE_SCAN_QR__ = function () {
    try {
      if (window.AgyNative && window.AgyNative.openQrScanner) {
        window.AgyNative.openQrScanner();
      }
    } catch (_) {}
  };
  window.__AGY_NATIVE_PICK_QR_PHOTO__ = function () {
    try {
      if (window.AgyNative && window.AgyNative.openQrPhotoPicker) {
        window.AgyNative.openQrPhotoPicker();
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
          String(payload.cascadeId || "")
        );
      }
    } catch (_) {}
  };

  if (window.__AGY_ANDROID_BRIDGE_INSTALLED__) return;
  window.__AGY_ANDROID_BRIDGE_INSTALLED__ = true;

  var initialQS = new URLSearchParams(window.location.search || "");
  var initialPairCode = (initialQS.get("pair_code") || initialQS.get("code") || "").trim();
  var autoPairSubmitted = false;

  function tryAutoSubmitPairForm() {
    if (!initialPairCode || autoPairSubmitted) return;
    var input = document.getElementById("code");
    var form = document.getElementById("f") || document.getElementById("pairForm");
    var btn = document.getElementById("btn");
    if (!input || !form || !btn) return;
    if (form.classList && form.classList.contains("hidden")) return;
    if (!input.value) input.value = initialPairCode;
    autoPairSubmitted = true;
    try {
      if (window.AgyNative && window.AgyNative.onPairCodeConsumed) {
        window.AgyNative.onPairCodeConsumed();
      }
    } catch (_) {}
    setTimeout(function () {
      try {
        if (typeof form.requestSubmit === "function") {
          form.requestSubmit(btn);
        } else {
          btn.click();
        }
      } catch (_) {}
    }, 80);
  }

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

  var lastThemeKey = "";
  function reportTheme() {
    try {
      var root = document.documentElement;
      var body = document.body;
      var bgRGB = (body && parseRGB(getComputedStyle(body).backgroundColor))
        || (root && parseRGB(getComputedStyle(root).backgroundColor));
      var isDark = false;
      var bgHex = "";
      if (bgRGB) {
        var lum = (0.2126 * bgRGB[0] + 0.7152 * bgRGB[1] + 0.0722 * bgRGB[2]) / 255;
        isDark = lum < 0.45;
        bgHex = toHex(bgRGB);
      } else {
        var dt = (root && (root.getAttribute("data-theme") || root.className || "")) || "";
        if (/dark/i.test(dt)) isDark = true;
        else if (/light/i.test(dt)) isDark = false;
        else if (window.matchMedia) isDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
        bgHex = isDark ? "#0e0f12" : "#fafafa";
      }
      var key = (isDark ? "1" : "0") + ":" + bgHex;
      if (key === lastThemeKey) return;
      lastThemeKey = key;
      if (window.AgyNative && window.AgyNative.onThemeChanged) {
        window.AgyNative.onThemeChanged(isDark, bgHex);
      }
    } catch (_) {}
  }

  reportTheme();
  tryAutoSubmitPairForm();
  try {
    var obs = new MutationObserver(function () {
      reportTheme();
      tryAutoSubmitPairForm();
    });
    if (document.documentElement) {
      obs.observe(document.documentElement, {
        attributes: true,
        attributeFilter: ["class", "style", "data-theme"],
        subtree: true
      });
    }
  } catch (_) {}
  try {
    if (window.matchMedia) {
      var mq = window.matchMedia("(prefers-color-scheme: dark)");
      if (mq.addEventListener) mq.addEventListener("change", reportTheme);
    }
  } catch (_) {}
})();
""".trimIndent()
