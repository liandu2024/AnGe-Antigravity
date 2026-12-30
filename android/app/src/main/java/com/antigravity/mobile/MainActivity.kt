package com.antigravity.mobile

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Bundle
import android.webkit.CookieManager
import android.webkit.PermissionRequest
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebView
import androidx.compose.ui.Alignment
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.windowInsetsPadding
import com.antigravity.mobile.data.EndpointFailoverTracker
import com.antigravity.mobile.ui.NativeFloatingToastData
import com.antigravity.mobile.ui.NativeTopFloatingToastHost
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.core.content.ContextCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import com.antigravity.mobile.data.CascadeNavigationTracker
import com.antigravity.mobile.data.PendingCascadeNavigation
import com.antigravity.mobile.data.GatewayStore
import com.antigravity.mobile.data.PairingLinkParser
import com.antigravity.mobile.ui.AnGeGravityTheme
import com.antigravity.mobile.ui.AndroidWebThemeUpdate
import com.antigravity.mobile.ui.GatewaySetupScreen
import com.antigravity.mobile.ui.WarmPrecisionColors
import com.antigravity.mobile.ui.WebWorkbenchView
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.MultiFormatReader
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.HybridBinarizer
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import org.json.JSONObject
import java.net.URI

class MainActivity : ComponentActivity() {
    private lateinit var store: GatewayStore

    private var showHostManager by mutableStateOf(false)
    private var webTheme by mutableStateOf<AndroidWebThemeUpdate?>(null)
    private var isVideoFullscreen by mutableStateOf(false)
    private var activeWebView: WebView? = null
    private var loadedPageNonce: Long? = null
    private var webScanNonce: Long? = null
    private var webPhotoNonce: Long? = null
    private var toast by mutableStateOf<NativeFloatingToastData?>(null)

    private var pendingFileCallback: ValueCallback<Array<Uri>>? = null
    private var pendingWebPermissionRequest: PermissionRequest? = null
    private val cascadeNavigationTracker = CascadeNavigationTracker()

    private val notificationPermissionLauncher =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { _ -> }

    private val qrLauncher = registerForActivityResult(ScanContract()) { result ->
        val attempt = webScanNonce
        webScanNonce = null
        val raw = result.contents?.trim() ?: return@registerForActivityResult
        handleScannedQrPayload(raw, attempt)
    }

    private val qrPhotoPickerLauncher =
        registerForActivityResult(ActivityResultContracts.GetContent()) { uri ->
            val attempt = webPhotoNonce
            webPhotoNonce = null
            if (uri == null) return@registerForActivityResult
            decodeQrFromUriAsync(uri, attempt)
        }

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
                            onOpenQrScanner = { launchQrScanner(state.reloadNonce) },
                            onPickQrPhoto = { launchQrPhotoPicker(state.reloadNonce) },
                            verifiedGatewayId = state.activeProfile?.verifiedGatewayId,
                            onPairCodeConsumed = store.consumePairCode(),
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
                                onOpenScanner = { launchQrScanner() },
                                onPickQrPhoto = { launchQrPhotoPicker() },
                                onConnectParsed = { parsed ->
                                    store.connect(parsed)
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
                            onOpenScanner = { launchQrScanner() },
                            onPickQrPhoto = { launchQrPhotoPicker() },
                            onConnectParsed = { parsed -> store.connect(parsed) },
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

    private fun launchQrScanner(attempt: Long? = null) {
        webScanNonce = attempt
        val options = ScanOptions().apply {
            setDesiredBarcodeFormats(ScanOptions.QR_CODE)
            setPrompt("扫描电脑端 aggy pair 配对二维码")
            setBeepEnabled(false)
            setOrientationLocked(false)
        }
        qrLauncher.launch(options)
    }

    private fun launchQrPhotoPicker(attempt: Long? = null) {
        webPhotoNonce = attempt
        runCatching {
            qrPhotoPickerLauncher.launch("image/*")
        }.onFailure {
            toast = NativeFloatingToastData(message = "无法打开系统相册", isError = true)
        }
    }

    private fun handleScannedQrPayload(raw: String, attempt: Long?) {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return

        val currentState = store.state.value
        if (attempt != null && attempt != currentState.reloadNonce) return
        val isCode = PairingLinkParser.isBareScanCode(trimmed)
        val parsed = if (isCode) null else PairingLinkParser.parse(trimmed)
        val wv = activeWebView

        if (parsed != null) {
            // A complete scan belongs to its own origin and pairing attempt.
            store.connect(parsed)
            showHostManager = false
            return
        }

        if (currentState.activeProfile != null && wv != null && !showHostManager &&
            isCode && attempt != null && attempt == loadedPageNonce
        ) {
            deliverQrToWebView(wv, trimmed)
        } else {
            toast = NativeFloatingToastData(message = "无法识别该配对二维码", isError = true)
        }
    }

    private fun deliverQrToWebView(webView: WebView, raw: String) {
        val quoted = JSONObject.quote(raw)
        webView.evaluateJavascript(
            "(function(){try{if(window.__agyReceiveQRCode){window.__agyReceiveQRCode($quoted);}}catch(_){}})();",
            null
        )
    }

    private fun deliverQrErrorToWebView(message: String, attempt: Long?) {
        val wv = activeWebView
        if (wv != null && attempt != null && attempt == loadedPageNonce && !showHostManager) {
            val quoted = JSONObject.quote(message)
            wv.evaluateJavascript(
                "(function(){try{if(window.__agyReceiveQRError){window.__agyReceiveQRError($quoted);}}catch(_){}})();",
                null
            )
        } else {
            toast = NativeFloatingToastData(message = message, isError = true)
        }
    }

    private fun decodeQrFromUriAsync(uri: Uri, attempt: Long?) {
        Thread {
            val decoded = runCatching {
                val bmp = decodeScaledBitmap(uri, 1600) ?: return@runCatching null
                try {
                    val width = bmp.width
                    val height = bmp.height
                    val pixels = IntArray(width * height)
                    bmp.getPixels(pixels, 0, width, 0, 0, width, height)
                    val source = RGBLuminanceSource(width, height, pixels)
                    val bitmap = BinaryBitmap(HybridBinarizer(source))
                    val hints = mapOf(
                        DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE),
                        DecodeHintType.TRY_HARDER to true
                    )
                    MultiFormatReader().decode(bitmap, hints)?.text?.trim()
                } finally {
                    bmp.recycle()
                }
            }.getOrNull()

            runOnUiThread {
                if (isFinishing || isDestroyed || (attempt != null && attempt != store.state.value.reloadNonce)) {
                    return@runOnUiThread
                }
                if (!decoded.isNullOrEmpty()) {
                    handleScannedQrPayload(decoded, attempt)
                } else {
                    deliverQrErrorToWebView("未在图片中识别到有效配对二维码", attempt)
                }
            }
        }.start()
    }

    private fun decodeScaledBitmap(uri: Uri, maxDim: Int): Bitmap? {
        val boundsOpts = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, boundsOpts) }
        if (boundsOpts.outWidth <= 0 || boundsOpts.outHeight <= 0) return null

        var sampleSize = 1
        val largest = maxOf(boundsOpts.outWidth, boundsOpts.outHeight)
        while (largest / sampleSize > maxDim) {
            sampleSize *= 2
        }
        val decodeOpts = BitmapFactory.Options().apply {
            inSampleSize = sampleSize
            inPreferredConfig = Bitmap.Config.ARGB_8888
        }
        return contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, decodeOpts) }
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
