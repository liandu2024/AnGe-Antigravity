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
import android.widget.Toast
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

    private var pendingFileCallback: ValueCallback<Array<Uri>>? = null
    private var pendingWebPermissionRequest: PermissionRequest? = null
    private var pendingOpenCascadeId: String? = null

    private val notificationPermissionLauncher =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { _ -> }

    private val qrLauncher = registerForActivityResult(ScanContract()) { result ->
        val raw = result.contents?.trim() ?: return@registerForActivityResult
        handleScannedQrPayload(raw)
    }

    private val qrPhotoPickerLauncher =
        registerForActivityResult(ActivityResultContracts.GetContent()) { uri ->
            if (uri == null) return@registerForActivityResult
            decodeQrFromUriAsync(uri)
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
                    LaunchedEffect(launchUrl) {
                        if (!launchUrl.isNullOrBlank()) {
                            GatewayNotificationService.syncStart(applicationContext, launchUrl)
                        }
                    }
                    if (launchUrl != null) {
                        WebWorkbenchView(
                            launchUrl = launchUrl,
                            reloadNonce = state.reloadNonce,
                            allowedHosts = state.allowedHosts,
                            fallbackEndpoint = state.nextFallbackEndpoint(),
                            onThemeChanged = { update -> webTheme = update },
                            onFullscreenChanged = { fs -> isVideoFullscreen = fs },
                            onOpenHostManager = { showHostManager = true },
                            onOpenQrScanner = { launchQrScanner() },
                            onPickQrPhoto = { launchQrPhotoPicker() },
                            onPairCodeConsumed = { store.consumePairCode() },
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
                                val cid = pendingOpenCascadeId
                                if (wv != null && !cid.isNullOrBlank()) {
                                    pendingOpenCascadeId = null
                                    dispatchOpenCascade(wv, cid)
                                }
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
        val cascadeId = intent?.getStringExtra(GatewayNotificationService.EXTRA_OPEN_CASCADE_ID)?.trim()
        if (!cascadeId.isNullOrEmpty()) {
            val wv = activeWebView
            if (wv != null) {
                dispatchOpenCascade(wv, cascadeId)
            } else {
                pendingOpenCascadeId = cascadeId
            }
        }
        val dataString = intent?.dataString ?: return
        if (store.handleIncomingUri(dataString)) {
            showHostManager = false
        }
    }

    private fun dispatchOpenCascade(wv: WebView, cascadeId: String) {
        val jsonArr = JSONObject().put("cid", cascadeId).toString()
        val js = "(function(){try{var cid=$jsonArr.cid;if(window.__agyOpenCascade){window.__agyOpenCascade(cid);}else if(cid){history.pushState(null,'','/c/'+cid);window.dispatchEvent(new PopStateEvent('popstate'));}}catch(_){}})();"
        wv.post { wv.evaluateJavascript(js, null) }
    }

    private fun requestNotificationPermissionIfNeeded() {
        if (android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.TIRAMISU) {
            if (!hasPermission(Manifest.permission.POST_NOTIFICATIONS)) {
                notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
    }

    private fun launchQrScanner() {
        val options = ScanOptions().apply {
            setDesiredBarcodeFormats(ScanOptions.QR_CODE)
            setPrompt("扫描电脑端 agy pair 配对二维码")
            setBeepEnabled(false)
            setOrientationLocked(false)
        }
        qrLauncher.launch(options)
    }

    private fun launchQrPhotoPicker() {
        runCatching {
            qrPhotoPickerLauncher.launch("image/*")
        }.onFailure {
            Toast.makeText(this, "无法打开系统相册", Toast.LENGTH_SHORT).show()
        }
    }

    private fun handleScannedQrPayload(raw: String) {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return

        val parsed = PairingLinkParser.parse(trimmed)
        val currentState = store.state.value
        val wv = activeWebView

        if (parsed != null) {
            val scannedHost = runCatching { URI(parsed.primaryUrl).host?.lowercase() }.getOrNull()
            if (currentState.activeProfile != null && wv != null && scannedHost != null && scannedHost in currentState.allowedHosts && !showHostManager) {
                deliverQrToWebView(wv, trimmed)
                return
            }
            store.connect(parsed)
            showHostManager = false
            return
        }

        if (currentState.activeProfile != null && wv != null && !showHostManager) {
            deliverQrToWebView(wv, trimmed)
        } else {
            Toast.makeText(this, "无法识别该配对二维码", Toast.LENGTH_SHORT).show()
        }
    }

    private fun deliverQrToWebView(webView: WebView, raw: String) {
        val quoted = JSONObject.quote(raw)
        webView.evaluateJavascript(
            "(function(){try{if(window.__agyReceiveQRCode){window.__agyReceiveQRCode($quoted);}}catch(_){}})();",
            null
        )
    }

    private fun deliverQrErrorToWebView(message: String) {
        val wv = activeWebView
        if (wv != null && store.state.value.activeProfile != null && !showHostManager) {
            val quoted = JSONObject.quote(message)
            wv.evaluateJavascript(
                "(function(){try{if(window.__agyReceiveQRError){window.__agyReceiveQRError($quoted);}}catch(_){}})();",
                null
            )
        } else {
            Toast.makeText(this, message, Toast.LENGTH_SHORT).show()
        }
    }

    private fun decodeQrFromUriAsync(uri: Uri) {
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
                if (!decoded.isNullOrEmpty()) {
                    handleScannedQrPayload(decoded)
                } else {
                    deliverQrErrorToWebView("未在图片中识别到有效配对二维码")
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
