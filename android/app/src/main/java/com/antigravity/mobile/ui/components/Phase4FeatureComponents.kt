package com.antigravity.mobile.ui.components

import android.graphics.BitmapFactory
import android.util.Base64
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.*
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.data.model.*
import com.antigravity.mobile.data.service.*
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.OnyxType
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

// region 1. BrowserViewerDialog (Remote Live Browser Frame Stream & Touch Takeover)

@Composable
fun BrowserViewerDialog(
    initialUrl: String? = null,
    initialTabId: String? = null,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val scope = rememberCoroutineScope()
    val api = ApiClient.defaultInstance

    var tabs by remember { mutableStateOf<List<BrowserViewerTab>>(emptyList()) }
    var activeTab by remember { mutableStateOf<BrowserViewerTab?>(null) }
    var sessionId by remember { mutableStateOf<String?>(null) }
    var controlToken by remember { mutableStateOf<String?>(null) }
    var frameBitmap by remember { mutableStateOf<ImageBitmap?>(null) }
    var frameWidthPx by remember { mutableIntStateOf(1280) }
    var frameHeightPx by remember { mutableIntStateOf(800) }
    var imageViewSize by remember { mutableStateOf(IntSize.Zero) }
    var urlInput by remember { mutableStateOf(initialUrl.orEmpty()) }
    var textInput by remember { mutableStateOf("") }
    var isLoading by remember { mutableStateOf(true) }
    var statusNotice by remember { mutableStateOf<String?>(null) }
    var errorMessage by remember { mutableStateOf<String?>(null) }
    var showTabMenu by remember { mutableStateOf(false) }

    suspend fun pullSingleFrame(sid: String, tid: String) {
        api?.fetchBrowserFrame(sid, tid)?.onSuccess { resp ->
            resp.tab?.let { t ->
                activeTab = t
                if (!t.url.isNullOrBlank() && urlInput.isBlank()) urlInput = t.url
            }
            if ((resp.widthPx ?: 0) > 0) frameWidthPx = resp.widthPx!!
            if ((resp.heightPx ?: 0) > 0) frameHeightPx = resp.heightPx!!
            val b64 = resp.imageData.orEmpty()
            if (b64.isNotBlank()) {
                val bmp = runCatching {
                    val pure = if (b64.contains(",")) b64.substringAfter(",") else b64
                    val bytes = Base64.decode(pure, Base64.DEFAULT)
                    BitmapFactory.decodeByteArray(bytes, 0, bytes.size)?.asImageBitmap()
                }.getOrNull()
                if (bmp != null) {
                    frameBitmap = bmp
                    if (resp.widthPx == null || resp.widthPx <= 0) frameWidthPx = bmp.width
                    if (resp.heightPx == null || resp.heightPx <= 0) frameHeightPx = bmp.height
                }
            }
            errorMessage = resp.error
        }
    }

    suspend fun ensureControlToken(): String? {
        controlToken?.let { return it }
        val sid = sessionId ?: return null
        val tid = activeTab?.tabId ?: return null
        val res = api?.takeoverBrowserTab(sid, tid, leaseSeconds = 90)?.getOrNull()
        val tok = res?.controlToken?.takeIf { it.isNotBlank() }
        if (tok != null) {
            controlToken = tok
            statusNotice = "已接管宿主浏览器控制权".loc
        } else {
            errorMessage = res?.error ?: "接管浏览器失败".loc
        }
        return tok
    }

    suspend fun sendAction(
        action: String,
        url: String? = null,
        inputKind: String? = null,
        xPx: Int? = null,
        yPx: Int? = null,
        deltaX: Double? = null,
        deltaY: Double? = null,
        key: String? = null,
        text: String? = null
    ) {
        val sid = sessionId ?: return
        val tid = activeTab?.tabId ?: return
        val tok = ensureControlToken() ?: return
        api?.controlBrowserTab(
            sessionId = sid,
            tabId = tid,
            controlToken = tok,
            action = action,
            url = url,
            inputKind = inputKind,
            xPx = xPx,
            yPx = yPx,
            deltaX = deltaX,
            deltaY = deltaY,
            key = key,
            text = text
        )?.onFailure { err ->
            errorMessage = err.message
        }
        delay(120)
        pullSingleFrame(sid, tid)
    }

    suspend fun openTab(targetTabId: String?, navigateToUrl: String? = null) {
        if (api == null) {
            errorMessage = "未配置网关地址".loc
            isLoading = false
            return
        }
        isLoading = true
        errorMessage = null
        val prevSid = sessionId
        val prevTid = activeTab?.tabId
        if (!prevSid.isNullOrBlank() && !prevTid.isNullOrBlank()) {
            controlToken?.let { api.releaseBrowserControl(prevSid, prevTid, it) }
            api.closeBrowserView(prevSid, prevTid)
        }
        controlToken = null
        sessionId = null

        val tabsRes = api.fetchBrowserTabs().getOrNull()
        if (tabsRes != null) {
            tabs = tabsRes.tabs
        }
        val chosenId = targetTabId?.takeIf { it.isNotBlank() }
            ?: tabs.firstOrNull { it.active == true }?.tabId
            ?: tabs.firstOrNull()?.tabId
        val openRes = api.openBrowserView(tabId = chosenId, leaseSeconds = 60).getOrElse { err ->
            errorMessage = err.message ?: "无法打开远程浏览器视图".loc
            isLoading = false
            return
        }
        if (!openRes.ok || openRes.sessionId.isNullOrBlank()) {
            errorMessage = openRes.error ?: "宿主浏览器未启动或无可用标签页".loc
            isLoading = false
            return
        }
        sessionId = openRes.sessionId
        val tab = openRes.tab ?: tabs.firstOrNull { it.tabId == chosenId }
        activeTab = tab
        urlInput = navigateToUrl?.takeIf { it.isNotBlank() } ?: tab?.url.orEmpty()
        isLoading = false

        if (!navigateToUrl.isNullOrBlank() && tab?.tabId != null) {
            sendAction(action = "BROWSER_VIEWER_CONTROL_ACTION_NAVIGATE", url = navigateToUrl)
        } else if (tab?.tabId != null) {
            pullSingleFrame(openRes.sessionId, tab.tabId)
        }
    }

    LaunchedEffect(Unit) {
        openTab(initialTabId, initialUrl)
    }

    // Periodic frame polling (~1.25fps) + lease renewal
    LaunchedEffect(sessionId, activeTab?.tabId) {
        val sid = sessionId ?: return@LaunchedEffect
        val tid = activeTab?.tabId ?: return@LaunchedEffect
        var tick = 0
        while (isActive) {
            delay(800)
            pullSingleFrame(sid, tid)
            tick++
            if (tick % 18 == 0) {
                api?.renewBrowserView(sid, tid, leaseSeconds = 60)
            }
        }
    }

    LaunchedEffect(Unit) {
        try {
            awaitCancellation()
        } finally {
            val sid = sessionId
            val tid = activeTab?.tabId
            val tok = controlToken
            if (!sid.isNullOrBlank() && !tid.isNullOrBlank()) {
                withContext(NonCancellable + Dispatchers.IO) {
                    withTimeoutOrNull(3_000L) {
                        try {
                            if (!tok.isNullOrBlank()) api?.releaseBrowserControl(sid, tid, tok)
                            api?.closeBrowserView(sid, tid)
                        } catch (e: CancellationException) {
                            throw e
                        } catch (_: Exception) {}
                    }
                }
            }
        }
    }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        Surface(
            modifier = Modifier.fillMaxSize(),
            color = colors.background
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .statusBarsPadding()
                    .navigationBarsPadding()
                    .imePadding()
            ) {
                // Top toolbar
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(colors.surface)
                        .padding(horizontal = 10.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    IconButton(onClick = onDismiss, modifier = Modifier.size(34.dp)) {
                        Icon(Icons.Default.Close, contentDescription = "关闭".loc, tint = colors.textPrimary)
                    }
                    IconButton(
                        onClick = { scope.launch { sendAction("BROWSER_VIEWER_CONTROL_ACTION_BACK") } },
                        modifier = Modifier.size(32.dp)
                    ) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                    }
                    IconButton(
                        onClick = { scope.launch { sendAction("BROWSER_VIEWER_CONTROL_ACTION_FORWARD") } },
                        modifier = Modifier.size(32.dp)
                    ) {
                        Icon(Icons.AutoMirrored.Filled.ArrowForward, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                    }
                    IconButton(
                        onClick = { scope.launch { sendAction("BROWSER_VIEWER_CONTROL_ACTION_RELOAD") } },
                        modifier = Modifier.size(32.dp)
                    ) {
                        Icon(Icons.Default.Refresh, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                    }
                    OutlinedTextField(
                        value = urlInput,
                        onValueChange = { urlInput = it },
                        singleLine = true,
                        shape = onyxRadius.fieldShape,
                        colors = onyxOutlinedTextFieldColors(),
                        placeholder = { Text("https://...", fontSize = 12.sp) },
                        textStyle = LocalTextStyle.current.copy(fontSize = 12.sp, fontFamily = FontFamily.Monospace),
                        modifier = Modifier.weight(1f).height(46.dp)
                    )
                    IconButton(
                        onClick = {
                            val target = urlInput.trim()
                            if (target.isNotEmpty()) {
                                val normalized = if (target.contains("://")) target else "https://$target"
                                urlInput = normalized
                                scope.launch { sendAction("BROWSER_VIEWER_CONTROL_ACTION_NAVIGATE", url = normalized) }
                            }
                        },
                        modifier = Modifier.size(34.dp)
                    ) {
                        Icon(Icons.Default.PlayArrow, contentDescription = "跳转".loc, tint = colors.accentIndigo)
                    }
                    if (tabs.size > 1) {
                        Box {
                            IconButton(onClick = { showTabMenu = true }, modifier = Modifier.size(34.dp)) {
                                Icon(Icons.Default.Tab, contentDescription = "切换标签页".loc, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                            }
                            OnyxDropdownMenu(expanded = showTabMenu, onDismissRequest = { showTabMenu = false }) {
                                tabs.forEach { t ->
                                    DropdownMenuItem(
                                        text = {
                                            Text(
                                                t.displayTitle,
                                                color = colors.textPrimary,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                                fontWeight = if (t.tabId == activeTab?.tabId) FontWeight.Bold else FontWeight.Normal
                                            )
                                        },
                                        onClick = {
                                            showTabMenu = false
                                            scope.launch { openTab(t.tabId) }
                                        }
                                    )
                                }
                            }
                        }
                    }
                }

                // Status / error strip
                if (errorMessage != null || statusNotice != null) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .background(if (errorMessage != null) colors.accentRed.copy(alpha = 0.12f) else colors.accentIndigo.copy(alpha = 0.1f))
                            .padding(horizontal = 12.dp, vertical = 5.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = errorMessage ?: statusNotice.orEmpty(),
                            fontSize = 12.sp,
                            color = if (errorMessage != null) colors.accentRed else colors.accentIndigo,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                // Live Frame Viewport
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                        .background(Color.Black),
                    contentAlignment = Alignment.Center
                ) {
                    val bmp = frameBitmap
                    if (isLoading && bmp == null) {
                        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            CircularProgressIndicator(color = Color.White, modifier = Modifier.size(28.dp))
                            Text("正在连接宿主浏览器画面...".loc, color = Color.White.copy(alpha = 0.8f), fontSize = 13.sp)
                        }
                    } else if (bmp != null) {
                        Image(
                            bitmap = bmp,
                            contentDescription = "宿主浏览器实时画面".loc,
                            contentScale = ContentScale.Fit,
                            modifier = Modifier
                                .fillMaxSize()
                                .onSizeChanged { imageViewSize = it }
                                .pointerInput(frameWidthPx, frameHeightPx, imageViewSize, sessionId, activeTab?.tabId) {
                                    detectTapGestures { offset ->
                                        val vw = imageViewSize.width.toFloat()
                                        val vh = imageViewSize.height.toFloat()
                                        if (vw <= 0f || vh <= 0f || frameWidthPx <= 0 || frameHeightPx <= 0) return@detectTapGestures
                                        val imgAspect = frameWidthPx.toFloat() / frameHeightPx.toFloat()
                                        val viewAspect = vw / vh
                                        val (drawW, drawH, padX, padY) = if (imgAspect > viewAspect) {
                                            val dw = vw
                                            val dh = vw / imgAspect
                                            Quad(dw, dh, 0f, (vh - dh) / 2f)
                                        } else {
                                            val dh = vh
                                            val dw = vh * imgAspect
                                            Quad(dw, dh, (vw - dw) / 2f, 0f)
                                        }
                                        val rx = ((offset.x - padX) / drawW).coerceIn(0f, 1f)
                                        val ry = ((offset.y - padY) / drawH).coerceIn(0f, 1f)
                                        val px = (rx * frameWidthPx).toInt()
                                        val py = (ry * frameHeightPx).toInt()
                                        scope.launch {
                                            sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_POINTER_DOWN", xPx = px, yPx = py)
                                            sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_POINTER_UP", xPx = px, yPx = py)
                                        }
                                    }
                                }
                        )
                    } else {
                        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text(errorMessage ?: "暂无浏览器画面".loc, color = Color.White.copy(alpha = 0.8f), fontSize = 13.sp)
                            OutlinedButton(
                                onClick = { scope.launch { openTab(activeTab?.tabId) } },
                                shape = LocalOnyxRadius.current.fieldShape
                            ) {
                                Text("重新连接".loc, color = Color.White)
                            }
                        }
                    }
                }

                // Bottom Controls
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(colors.surface)
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        val controlling = !controlToken.isNullOrBlank()
                        val controlBtnShape = LocalOnyxRadius.current.fieldShape
                        FilledTonalButton(
                            onClick = {
                                scope.launch {
                                    if (controlling) {
                                        val sid = sessionId
                                        val tid = activeTab?.tabId
                                        val tok = controlToken
                                        if (sid != null && tid != null && tok != null) {
                                            api?.releaseBrowserControl(sid, tid, tok)
                                        }
                                        controlToken = null
                                        statusNotice = "已释放控制权".loc
                                    } else {
                                        ensureControlToken()
                                    }
                                }
                            },
                            shape = controlBtnShape,
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.height(32.dp)
                        ) {
                            Text(if (controlling) "释放接管".loc else "点击接管".loc, fontSize = 12.sp)
                        }
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_WHEEL", xPx = frameWidthPx / 2, yPx = frameHeightPx / 2, deltaY = -420.0)
                                }
                            },
                            shape = controlBtnShape,
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.height(32.dp)
                        ) { Text("↑ 上滚".loc, fontSize = 12.sp) }
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_WHEEL", xPx = frameWidthPx / 2, yPx = frameHeightPx / 2, deltaY = 420.0)
                                }
                            },
                            shape = controlBtnShape,
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.height(32.dp)
                        ) { Text("↓ 下滚".loc, fontSize = 12.sp) }
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_KEY_DOWN", key = "Enter")
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_KEY_UP", key = "Enter")
                                }
                            },
                            shape = controlBtnShape,
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.height(32.dp)
                        ) { Text("Enter", fontSize = 12.sp) }
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_KEY_DOWN", key = "Backspace")
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_KEY_UP", key = "Backspace")
                                }
                            },
                            shape = controlBtnShape,
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.height(32.dp)
                        ) { Text("⌫", fontSize = 12.sp) }
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_KEY_DOWN", key = "Escape")
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_KEY_UP", key = "Escape")
                                }
                            },
                            shape = controlBtnShape,
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.height(32.dp)
                        ) { Text("Esc", fontSize = 12.sp) }
                    }

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        OutlinedTextField(
                            value = textInput,
                            onValueChange = { textInput = it },
                            placeholder = { Text("输入并粘贴文本到页面焦点...".loc, fontSize = 13.sp) },
                            singleLine = true,
                            shape = onyxRadius.fieldShape,
                            colors = onyxOutlinedTextFieldColors(),
                            modifier = Modifier.weight(1f)
                        )
                        Button(
                            enabled = textInput.isNotEmpty(),
                            shape = onyxRadius.fieldShape,
                            colors = onyxPrimaryButtonColors(),
                            onClick = {
                                val txt = textInput
                                textInput = ""
                                scope.launch {
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_PASTE", text = txt)
                                }
                            }
                        ) {
                            Text("发送".loc, fontSize = 13.sp)
                        }
                    }
                }
            }
        }
    }
}

private data class Quad(val a: Float, val b: Float, val c: Float, val d: Float)

// endregion

// region 2. OAuthHybridDialog (Plugin & MCP OAuth Hybrid Closure)

@Composable
fun OAuthHybridDialog(
    title: String,
    startResponse: OAuthStartResponse,
    mcpServerName: String? = null,
    onDismiss: () -> Unit,
    onCompleted: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val uriHandler = LocalUriHandler.current
    val scope = rememberCoroutineScope()
    val api = ApiClient.defaultInstance

    var callbackUrlInput by remember { mutableStateOf("") }
    var mcpCodeInput by remember { mutableStateOf("") }
    var isSubmitting by remember { mutableStateOf(false) }
    var notice by remember { mutableStateOf<String?>(null) }
    var errorMsg by remember { mutableStateOf<String?>(null) }
    var showHostBrowser by remember { mutableStateOf(false) }

    val authUrl = startResponse.authUrl.orEmpty()

    AlertDialog(
        onDismissRequest = onDismiss,
        shape = onyxRadius.panelShape,
        containerColor = colors.surface,
        tonalElevation = 0.dp,
        titleContentColor = colors.textPrimary,
        textContentColor = colors.textSecondary,
        title = {
            Text(title, fontSize = 16.sp, fontWeight = FontWeight.Bold, color = colors.textPrimary)
        },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                if (startResponse.isLoopbackCallback) {
                    Text(
                        text = "该认证使用电脑本机回调地址 (127.0.0.1 / localhost)。推荐直接在宿主浏览器接管完成登录，或在手机浏览器登录后将回调链接粘贴回此处转发给电脑端。".loc,
                        fontSize = 13.sp,
                        color = colors.textSecondary,
                        lineHeight = 17.sp
                    )
                } else {
                    Text(
                        text = "请打开下方授权链接完成登录，完成后点击「完成并刷新」。".loc,
                        fontSize = 13.sp,
                        color = colors.textSecondary
                    )
                }

                val hasValidHttpAuthUrl = authUrl.startsWith("https://", ignoreCase = true) ||
                    authUrl.startsWith("http://", ignoreCase = true)
                if (hasValidHttpAuthUrl) {
                    if (startResponse.isLoopbackCallback) {
                        Button(
                            onClick = { showHostBrowser = true },
                            modifier = Modifier.fillMaxWidth(),
                            shape = onyxRadius.fieldShape,
                            colors = onyxPrimaryButtonColors()
                        ) {
                            Text("在宿主浏览器直接接管登录".loc, fontSize = 13.sp)
                        }
                    }
                    OutlinedButton(
                        onClick = { runCatching { uriHandler.openUri(authUrl) } },
                        modifier = Modifier.fillMaxWidth(),
                        shape = onyxRadius.fieldShape
                    ) {
                        Text("在手机系统浏览器打开".loc, fontSize = 13.sp)
                    }
                } else {
                    Text(
                        text = startResponse.error?.takeIf { it.isNotBlank() }
                            ?: "未获取到有效的授权链接，请关闭对话框后重试。".loc,
                        fontSize = 13.sp,
                        color = colors.accentOrange,
                        lineHeight = 17.sp
                    )
                }

                if (startResponse.isLoopbackCallback) {
                    HorizontalDivider(color = colors.border.copy(alpha = 0.5f))
                    Text("备用：粘贴回调 URL 转发至电脑".loc, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = colors.textSecondary)
                    OutlinedTextField(
                        value = callbackUrlInput,
                        onValueChange = { callbackUrlInput = it },
                        placeholder = { Text("http://127.0.0.1:.../callback?code=...", fontSize = 12.sp) },
                        singleLine = true,
                        shape = onyxRadius.fieldShape,
                        colors = onyxOutlinedTextFieldColors(),
                        modifier = Modifier.fillMaxWidth()
                    )
                    FilledTonalButton(
                        enabled = !isSubmitting && callbackUrlInput.trim().startsWith("http"),
                        shape = onyxRadius.fieldShape,
                        onClick = {
                            isSubmitting = true
                            errorMsg = null
                            scope.launch {
                                api?.forwardLoopbackOAuthCallback(callbackUrlInput.trim())
                                    ?.onSuccess { resp ->
                                        if (resp.ok) {
                                            notice = resp.message ?: "回调已成功转发至电脑端".loc
                                            onCompleted()
                                        } else {
                                            errorMsg = resp.error ?: "转发失败".loc
                                        }
                                    }
                                    ?.onFailure { errorMsg = it.message }
                                isSubmitting = false
                            }
                        },
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text(if (isSubmitting) "正在转发...".loc else "转发回调完成授权".loc, fontSize = 13.sp)
                    }
                }

                if (!mcpServerName.isNullOrBlank()) {
                    HorizontalDivider(color = colors.border.copy(alpha = 0.5f))
                    Text("或手动提交 MCP 授权码 (Code)".loc, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = colors.textSecondary)
                    OutlinedTextField(
                        value = mcpCodeInput,
                        onValueChange = { mcpCodeInput = it },
                        placeholder = { Text("授权码 code".loc, fontSize = 12.sp) },
                        singleLine = true,
                        shape = onyxRadius.fieldShape,
                        colors = onyxOutlinedTextFieldColors(),
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedButton(
                        enabled = !isSubmitting && mcpCodeInput.isNotBlank(),
                        shape = onyxRadius.fieldShape,
                        onClick = {
                            isSubmitting = true
                            errorMsg = null
                            scope.launch {
                                api?.completeMcpOAuth(mcpServerName, mcpCodeInput.trim())
                                    ?.onSuccess {
                                        notice = "MCP 授权已提交".loc
                                        onCompleted()
                                    }
                                    ?.onFailure { errorMsg = it.message }
                                isSubmitting = false
                            }
                        },
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text("提交 MCP 授权码".loc, fontSize = 13.sp)
                    }
                }

                notice?.let { Text(it, fontSize = 12.sp, color = colors.accentGreen) }
                errorMsg?.let { Text(it, fontSize = 12.sp, color = colors.accentRed) }
            }
        },
        confirmButton = {
            TextButton(onClick = { onCompleted(); onDismiss() }) {
                Text("完成并刷新".loc, color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("关闭".loc, color = colors.textSecondary)
            }
        }
    )

    if (showHostBrowser && authUrl.isNotBlank()) {
        BrowserViewerDialog(
            initialUrl = authUrl,
            onDismiss = {
                showHostBrowser = false
                onCompleted()
            }
        )
    }
}

// endregion

// region 3. HostUpdatesSubpageContent (Host Updates: Antigravity Desktop + mgy Gateway)

@Composable
fun HostUpdatesSubpageContent(
    initialDesktopStatus: DesktopUpdateStatus? = null,
    initialGatewayStatus: GatewaySelfUpdateStatus? = null,
    refreshSignal: Int = 0,
    onBusyChange: ((Boolean) -> Unit)? = null,
    onStatusUpdated: ((DesktopUpdateStatus?, GatewaySelfUpdateStatus?) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val scope = rememberCoroutineScope()
    val api = ApiClient.defaultInstance

    var desktopStatus by remember { mutableStateOf(initialDesktopStatus) }
    var changelog by remember { mutableStateOf<String?>(null) }
    var isLoading by remember { mutableStateOf(true) }
    var isApplyingDesktop by remember { mutableStateOf(false) }
    var showConfirmDesktopApply by remember { mutableStateOf(false) }
    var desktopResultNotice by remember { mutableStateOf<String?>(null) }
    var desktopErrorMsg by remember { mutableStateOf<String?>(null) }

    var gatewayStatus by remember { mutableStateOf(initialGatewayStatus) }
    var isApplyingGateway by remember { mutableStateOf(false) }
    var isWaitingGatewayReconnect by remember { mutableStateOf(false) }
    var showConfirmGatewayApply by remember { mutableStateOf(false) }
    var gatewayResultNotice by remember { mutableStateOf<String?>(null) }
    var gatewayErrorMsg by remember { mutableStateOf<String?>(null) }
    var gatewayUnsupported by remember { mutableStateOf(false) }
    var pollJob by remember { mutableStateOf<Job?>(null) }

    val isGatewayBusy = isApplyingGateway || isWaitingGatewayReconnect || (gatewayStatus?.isInProgress == true)
    val anyHasUpdate = (desktopStatus?.updateAvailable == true) || (gatewayStatus?.updateAvailable == true)
    val hasAnyLoadedData = desktopStatus != null || gatewayStatus != null
    val bothFailed = !isLoading && !hasAnyLoadedData && (desktopErrorMsg != null || gatewayErrorMsg != null)

    LaunchedEffect(isLoading, isGatewayBusy) {
        onBusyChange?.invoke(isLoading || isGatewayBusy)
    }

    fun startPollingGateway(previousVersion: String, expectedVersion: String?) {
        pollJob?.cancel()
        pollJob = scope.launch {
            var sawRestarting = (gatewayStatus?.state == "restarting")
            var consecutiveErrors = 0
            for (attempt in 0 until 180) {
                if (!isActive) return@launch
                delay(1200)
                if (!isActive) return@launch

                val res = api?.fetchGatewaySelfUpdateStatus(refresh = false)
                if (res != null && res.isSuccess) {
                    val st = res.getOrNull() ?: continue
                    consecutiveErrors = 0
                    gatewayStatus = st

                    if (st.state == "restarting") {
                        sawRestarting = true
                        isWaitingGatewayReconnect = true
                        continue
                    }
                    if (st.isInProgress) {
                        continue
                    }
                    if (st.state == "failed") {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayErrorMsg = st.error?.takeIf { it.isNotBlank() } ?: "agy 网关更新失败".loc
                        onStatusUpdated?.invoke(desktopStatus, st)
                        return@launch
                    }

                    val cur = st.currentVersion.orEmpty()
                    val versionChanged = cur.isNotBlank() && previousVersion.isNotBlank() && cur != previousVersion
                    val reachedExpected = !expectedVersion.isNullOrBlank() && cur == expectedVersion
                    if (sawRestarting || versionChanged || reachedExpected || st.state == "completed") {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayResultNotice = if (cur.isNotBlank() && (sawRestarting || versionChanged || reachedExpected)) {
                            "agy 网关已升级至 v%s".loc(cur)
                        } else {
                            st.stageMessage?.takeIf { it.isNotBlank() } ?: "agy 网关更新完成".loc
                        }
                        val refreshed = api.fetchGatewaySelfUpdateStatus(refresh = true).getOrNull()
                        if (refreshed != null) {
                            gatewayStatus = refreshed
                            onStatusUpdated?.invoke(desktopStatus, refreshed)
                        } else {
                            onStatusUpdated?.invoke(desktopStatus, st)
                        }
                        return@launch
                    }
                } else {
                    consecutiveErrors++
                    if (sawRestarting || isApplyingGateway) {
                        isWaitingGatewayReconnect = true
                        if (consecutiveErrors >= 35) {
                            isApplyingGateway = false
                            isWaitingGatewayReconnect = false
                            gatewayErrorMsg = "网关重启重连超时，请刷新检查状态".loc
                            return@launch
                        }
                    } else if (consecutiveErrors >= 5) {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayErrorMsg = res?.exceptionOrNull()?.message ?: "检查更新失败".loc
                        return@launch
                    }
                }
            }
            isApplyingGateway = false
            isWaitingGatewayReconnect = false
            gatewayErrorMsg = "等待更新超时，请刷新检查当前版本".loc
        }
    }

    fun loadAll(forceGatewayRefresh: Boolean) {
        scope.launch {
            isLoading = true
            desktopErrorMsg = null
            gatewayErrorMsg = null

            val desktopJob = launch {
                api?.fetchDesktopUpdateStatus()
                    ?.onSuccess { desktopStatus = it }
                    ?.onFailure { desktopErrorMsg = it.message }
                api?.fetchDesktopChangelog()?.onSuccess { changelog = it.markdown }
            }
            val gatewayJob = launch {
                api?.fetchGatewaySelfUpdateStatus(refresh = forceGatewayRefresh)
                    ?.onSuccess { st ->
                        gatewayUnsupported = false
                        gatewayStatus = st
                        if (st.state == "failed" && !st.error.isNullOrBlank()) {
                            gatewayErrorMsg = st.error
                        }
                        if (st.isInProgress) {
                            startPollingGateway(
                                previousVersion = st.currentVersion.orEmpty(),
                                expectedVersion = st.targetVersion ?: st.latestVersion
                            )
                        }
                    }
                    ?.onFailure { err ->
                        val msg = err.message.orEmpty()
                        if (msg.contains("HTTP 404")) {
                            gatewayUnsupported = true
                        } else {
                            gatewayErrorMsg = msg
                        }
                    }
            }
            desktopJob.join()
            gatewayJob.join()
            onStatusUpdated?.invoke(desktopStatus, gatewayStatus)
            isLoading = false
        }
    }

    LaunchedEffect(Unit) {
        if (desktopStatus == null && initialDesktopStatus != null) desktopStatus = initialDesktopStatus
        if (gatewayStatus == null && initialGatewayStatus != null) gatewayStatus = initialGatewayStatus
        loadAll(forceGatewayRefresh = false)
    }

    LaunchedEffect(refreshSignal) {
        if (refreshSignal > 0 && !isLoading && !isGatewayBusy) {
            loadAll(forceGatewayRefresh = true)
        }
    }

    DisposableEffect(Unit) {
        onDispose {
            pollJob?.cancel()
            pollJob = null
        }
    }

    val dCur = desktopStatus?.currentVersion?.takeIf { it.isNotBlank() }?.let { "v$it" }
        ?: if (desktopErrorMsg != null) "未连接".loc else "-"
    val dLatest = desktopStatus?.latestVersion?.takeIf { it.isNotBlank() }?.let { "v$it" }
    val gCur = gatewayStatus?.currentVersion?.takeIf { it.isNotBlank() }?.let { "v$it" } ?: "-"
    val gLatest = gatewayStatus?.latestVersion?.takeIf { it.isNotBlank() }?.let { "v$it" }

    val heroAccentColor = when {
        isLoading && !hasAnyLoadedData -> colors.textSecondary
        bothFailed -> colors.accentOrange
        anyHasUpdate || isGatewayBusy -> colors.accentIndigo
        else -> colors.accentGreen
    }
    val heroTitle = when {
        isLoading && !hasAnyLoadedData -> "正在检查更新...".loc
        bothFailed -> "检查更新失败".loc
        isWaitingGatewayReconnect -> "正在重启网关...".loc
        anyHasUpdate -> "发现新版本".loc
        else -> "已是最新版本".loc
    }
    val heroSubtitle: String? = when {
        isLoading && !hasAnyLoadedData -> null
        bothFailed -> null
        isWaitingGatewayReconnect -> "agy 网关正在重启并恢复连接，请稍候".loc
        desktopStatus?.updateAvailable == true && gatewayStatus?.updateAvailable == true ->
            "Antigravity 桌面端与 agy 网关均有新版本".loc
        desktopStatus?.updateAvailable == true ->
            if (dLatest != null) "桌面端可升级至 %s".loc(dLatest) else "检测到可用的桌面端新版本".loc
        gatewayStatus?.updateAvailable == true ->
            if (gLatest != null) "agy 网关可升级至 %s".loc(gLatest) else "检测到可用的 agy 网关新版本".loc
        desktopStatus != null && gatewayStatus != null ->
            "宿主机 Antigravity 与 agy 网关均已是最新版本".loc
        gatewayStatus != null -> "宿主机 agy 网关已是最新版本".loc
        desktopStatus != null -> "宿主机 Antigravity 已是最新版本".loc
        else -> null
    }

    val gatewayStageLabel = when {
        isWaitingGatewayReconnect -> "正在重启网关并自动重连...".loc
        !gatewayStatus?.stageMessage.isNullOrBlank() -> gatewayStatus?.stageMessage.orEmpty()
        gatewayStatus?.state == "checking" -> "正在检查 mgy 最新版本...".loc
        gatewayStatus?.state == "downloading" -> "正在下载 mgy 新版本...".loc
        gatewayStatus?.state == "verifying" -> "正在校验文件完整性...".loc
        gatewayStatus?.state == "replacing" -> "正在替换网关程序...".loc
        gatewayStatus?.state == "restarting" -> "正在重启网关并自动重连...".loc
        else -> "正在更新 agy 网关...".loc
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 18.dp, vertical = 22.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        // Hero Status Section (aligned with iOS DesktopUpdateSheet)
        Column(
            modifier = Modifier.fillMaxWidth().padding(top = 8.dp, bottom = 4.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            Box(contentAlignment = Alignment.BottomEnd) {
                Box(
                    modifier = Modifier
                        .size(76.dp)
                        .clip(CircleShape)
                        .background(heroAccentColor.copy(alpha = 0.13f))
                        .border(1.dp, heroAccentColor.copy(alpha = 0.22f), CircleShape),
                    contentAlignment = Alignment.Center
                ) {
                    if ((isLoading && !hasAnyLoadedData) || isGatewayBusy) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(26.dp),
                            strokeWidth = 2.5.dp,
                            color = heroAccentColor
                        )
                    } else {
                        Icon(
                            imageVector = Icons.Default.Computer,
                            contentDescription = null,
                            tint = if (anyHasUpdate) colors.accentIndigo else colors.textPrimary,
                            modifier = Modifier.size(32.dp)
                        )
                    }
                }
                if (!isGatewayBusy && !(isLoading && !hasAnyLoadedData) && (bothFailed || anyHasUpdate || hasAnyLoadedData)) {
                    val badgeIcon = when {
                        bothFailed -> Icons.Default.Error
                        anyHasUpdate -> Icons.Default.ArrowCircleDown
                        else -> Icons.Default.CheckCircle
                    }
                    Box(
                        modifier = Modifier
                            .offset(x = 2.dp, y = 2.dp)
                            .size(26.dp)
                            .clip(CircleShape)
                            .background(colors.background),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = badgeIcon,
                            contentDescription = null,
                            tint = heroAccentColor,
                            modifier = Modifier.size(22.dp)
                        )
                    }
                }
            }

            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier.padding(horizontal = 12.dp)
            ) {
                Text(
                    text = heroTitle,
                    fontSize = 20.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textPrimary,
                    textAlign = TextAlign.Center
                )
                if (!heroSubtitle.isNullOrBlank()) {
                    Text(
                        text = heroSubtitle,
                        fontSize = 14.sp,
                        color = colors.textSecondary,
                        textAlign = TextAlign.Center,
                        lineHeight = 19.sp
                    )
                }
            }
        }

        if (hasAnyLoadedData || !isLoading) {
            // Section 1: Antigravity Desktop
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "Antigravity 桌面端".loc,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary
                    )
                    if (desktopStatus?.updateAvailable == true) {
                        Text(
                            text = "有更新".loc,
                            color = colors.onAccent,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier
                                .clip(LocalOnyxRadius.current.microShape)
                                .background(colors.accentIndigo)
                                .padding(horizontal = 7.dp, vertical = 2.dp)
                        )
                    }
                }

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.cardShape)
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, onyxRadius.cardShape)
                ) {
                    HostUpdateVersionRow(
                        label = "当前桌面端版本".loc,
                        value = dCur,
                        valueColor = if (desktopStatus != null) colors.textPrimary else colors.textSecondary,
                        bold = true
                    )
                    if (dLatest != null) {
                        HorizontalDivider(
                            modifier = Modifier.padding(start = 16.dp),
                            color = colors.separator.copy(alpha = 0.45f),
                            thickness = 0.5.dp
                        )
                        HostUpdateVersionRow(
                            label = "最新可用版本".loc,
                            value = dLatest,
                            valueColor = if (desktopStatus?.updateAvailable == true) colors.accentIndigo else colors.textSecondary,
                            bold = desktopStatus?.updateAvailable == true
                        )
                    }
                }

                if ((desktopStatus?.runningCount ?: 0) > 0 && desktopStatus?.updateAvailable == true) {
                    Text(
                        text = "注意：电脑端当前有 %d 个活跃会话运行中，应用更新会重启 Antigravity 桌面客户端。".loc(desktopStatus?.runningCount ?: 0),
                        fontSize = 13.sp,
                        color = colors.accentOrange,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.fieldShape)
                            .background(colors.accentOrange.copy(alpha = 0.11f))
                            .padding(horizontal = 14.dp, vertical = 10.dp)
                    )
                }
                desktopResultNotice?.let {
                    Text(
                        text = it,
                        fontSize = 13.sp,
                        color = colors.accentGreen,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.fieldShape)
                            .background(colors.accentGreen.copy(alpha = 0.11f))
                            .padding(horizontal = 14.dp, vertical = 10.dp)
                    )
                }
                desktopErrorMsg?.let {
                    val errColor = if (desktopStatus == null) colors.accentOrange else colors.accentRed
                    Text(
                        text = it,
                        fontSize = 13.sp,
                        color = errColor,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.fieldShape)
                            .background(errColor.copy(alpha = 0.11f))
                            .padding(horizontal = 14.dp, vertical = 10.dp)
                    )
                }

                if (desktopStatus?.updateAvailable == true && desktopResultNotice == null) {
                    Button(
                        enabled = !isApplyingDesktop,
                        onClick = { showConfirmDesktopApply = true },
                        modifier = Modifier.fillMaxWidth().height(46.dp),
                        shape = onyxRadius.fieldShape,
                        colors = onyxPrimaryButtonColors()
                    ) {
                        Text(
                            text = if (isApplyingDesktop) "正在触发更新...".loc else "立即更新桌面端".loc,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
            }

            // Section 2: mgy Gateway
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "agy 网关".loc,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary
                    )
                    if (gatewayStatus?.updateAvailable == true && !isGatewayBusy) {
                        Text(
                            text = "有更新".loc,
                            color = colors.onAccent,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier
                                .clip(LocalOnyxRadius.current.microShape)
                                .background(colors.accentIndigo)
                                .padding(horizontal = 7.dp, vertical = 2.dp)
                        )
                    }
                }

                if (gatewayUnsupported) {
                    Text(
                        text = "当前网关版本暂不支持远程自更新检测，请在电脑端执行 agy update 升级。".loc,
                        fontSize = 13.sp,
                        color = colors.textSecondary,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.cardShape)
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, onyxRadius.cardShape)
                            .padding(horizontal = 16.dp, vertical = 14.dp)
                    )
                } else {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.cardShape)
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, onyxRadius.cardShape)
                    ) {
                        HostUpdateVersionRow(
                            label = "当前网关版本".loc,
                            value = gCur,
                            valueColor = if (gatewayStatus != null) colors.textPrimary else colors.textSecondary,
                            bold = true
                        )
                        if (gLatest != null) {
                            HorizontalDivider(
                                modifier = Modifier.padding(start = 16.dp),
                                color = colors.separator.copy(alpha = 0.45f),
                                thickness = 0.5.dp
                            )
                            HostUpdateVersionRow(
                                label = "最新可用版本".loc,
                                value = gLatest,
                                valueColor = if (gatewayStatus?.updateAvailable == true) colors.accentIndigo else colors.textSecondary,
                                bold = gatewayStatus?.updateAvailable == true
                            )
                        } else if (!gatewayStatus?.checkError.isNullOrBlank()) {
                            HorizontalDivider(
                                modifier = Modifier.padding(start = 16.dp),
                                color = colors.separator.copy(alpha = 0.45f),
                                thickness = 0.5.dp
                            )
                            HostUpdateVersionRow(
                                label = "最新可用版本".loc,
                                value = "检测失败".loc,
                                valueColor = colors.accentOrange,
                                bold = false
                            )
                        }
                    }

                    if (isGatewayBusy) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(onyxRadius.fieldShape)
                                .background(colors.accentIndigo.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(16.dp),
                                strokeWidth = 2.dp,
                                color = colors.accentIndigo
                            )
                            Text(
                                text = gatewayStageLabel,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.accentIndigo
                            )
                        }
                    }

                    if ((gatewayStatus?.runningCount ?: 0) > 0 && gatewayStatus?.updateAvailable == true && !isGatewayBusy) {
                        Text(
                            text = "当前有 %d 个活跃会话运行中，重启网关会短暂断开重连，不会中断电脑端任务。".loc(gatewayStatus?.runningCount ?: 0),
                            fontSize = 13.sp,
                            color = colors.accentOrange,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(onyxRadius.fieldShape)
                                .background(colors.accentOrange.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 10.dp)
                        )
                    }

                    gatewayResultNotice?.let {
                        Text(
                            text = it,
                            fontSize = 13.sp,
                            color = colors.accentGreen,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(onyxRadius.fieldShape)
                                .background(colors.accentGreen.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 10.dp)
                        )
                    }
                    gatewayErrorMsg?.let {
                        Text(
                            text = it,
                            fontSize = 13.sp,
                            color = colors.accentRed,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(onyxRadius.fieldShape)
                                .background(colors.accentRed.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 10.dp)
                        )
                    }

                    if (gatewayStatus?.updateAvailable == true && !isGatewayBusy) {
                        if (gatewayStatus?.canSelfUpdate == true) {
                            Button(
                                onClick = { showConfirmGatewayApply = true },
                                modifier = Modifier.fillMaxWidth().height(46.dp),
                                shape = onyxRadius.fieldShape,
                                colors = onyxPrimaryButtonColors()
                            ) {
                                Text(
                                    text = "升级并重启 agy 网关".loc,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                            }
                        } else {
                            Text(
                                text = gatewayStatus?.cannotUpdateReason?.takeIf { it.isNotBlank() }
                                    ?: "当前安装环境不支持一键覆盖，请在电脑端执行 agy update 升级。".loc,
                                fontSize = 13.sp,
                                color = colors.accentOrange,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(onyxRadius.fieldShape)
                                    .background(colors.accentOrange.copy(alpha = 0.11f))
                                    .padding(horizontal = 14.dp, vertical = 10.dp)
                            )
                        }
                    }
                }
            }

            val md = changelog?.trim().orEmpty()
            if (md.isNotEmpty()) {
                Column(
                    modifier = Modifier.fillMaxWidth(),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "桌面端更新日志".loc,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary,
                        modifier = Modifier.padding(horizontal = 4.dp)
                    )
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.cardShape)
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, onyxRadius.cardShape)
                            .padding(16.dp)
                    ) {
                        MarkdownContentView(content = md)
                    }
                }
            }
        }

        Spacer(modifier = Modifier.height(12.dp))
    }

    if (showConfirmDesktopApply) {
        AlertDialog(
            onDismissRequest = { showConfirmDesktopApply = false },
            shape = onyxRadius.panelShape,
            containerColor = colors.surface,
            tonalElevation = 0.dp,
            titleContentColor = colors.textPrimary,
            textContentColor = colors.textSecondary,
            title = { Text("确认重启并更新桌面端？".loc, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    "更新期间电脑端 Antigravity 将短暂重启，移动端网关会在重启完成后自动重连。".loc,
                    fontSize = 13.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        showConfirmDesktopApply = false
                        isApplyingDesktop = true
                        desktopErrorMsg = null
                        scope.launch {
                            api?.applyDesktopUpdate()
                                ?.onSuccess { resp ->
                                    if (resp.ok) desktopResultNotice = resp.message ?: "已下发桌面端更新指令".loc
                                    else desktopErrorMsg = resp.error ?: "触发更新失败".loc
                                }
                                ?.onFailure { desktopErrorMsg = it.message }
                            isApplyingDesktop = false
                        }
                    },
                    shape = onyxRadius.fieldShape,
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentOrange, contentColor = Color.White)
                ) {
                    Text("确认更新".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { showConfirmDesktopApply = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    if (showConfirmGatewayApply) {
        AlertDialog(
            onDismissRequest = { showConfirmGatewayApply = false },
            shape = onyxRadius.panelShape,
            containerColor = colors.surface,
            tonalElevation = 0.dp,
            titleContentColor = colors.textPrimary,
            textContentColor = colors.textSecondary,
            title = { Text("确认更新并重启 agy 网关？".loc, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    "电脑端将下载校验最新 agy 网关并重启，期间手机会短暂断开并自动恢复连接。".loc,
                    fontSize = 13.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        showConfirmGatewayApply = false
                        isApplyingGateway = true
                        gatewayErrorMsg = null
                        gatewayResultNotice = null
                        val prevVer = gatewayStatus?.currentVersion.orEmpty()
                        val expectedVer = gatewayStatus?.latestVersion
                        scope.launch {
                            api?.applyGatewaySelfUpdate()
                                ?.onSuccess { resp ->
                                    if (resp.ok) {
                                        startPollingGateway(previousVersion = prevVer, expectedVersion = expectedVer)
                                    } else {
                                        isApplyingGateway = false
                                        gatewayErrorMsg = resp.error ?: "触发 agy 网关更新失败".loc
                                    }
                                }
                                ?.onFailure {
                                    isApplyingGateway = false
                                    gatewayErrorMsg = it.message ?: "触发 agy 网关更新失败".loc
                                }
                        }
                    },
                    shape = onyxRadius.fieldShape,
                    colors = onyxPrimaryButtonColors()
                ) {
                    Text("确认升级并重启".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { showConfirmGatewayApply = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }
}

@Composable
private fun HostUpdateVersionRow(
    label: String,
    value: String,
    valueColor: Color,
    bold: Boolean = false
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Text(label, fontSize = 14.sp, color = colors.textSecondary)
        Text(
            text = value,
            fontSize = 15.sp,
            style = OnyxType.tabular,
            fontWeight = if (bold) FontWeight.SemiBold else FontWeight.Medium,
            color = valueColor
        )
    }
}

// endregion

// region 4. WorkspaceSearchTab (Embedded inside CascadeChangesSheet)

enum class WorkspaceSearchMode { CODE, FILES }

@Composable
fun WorkspaceSearchTab(
    cascadeId: String,
    mode: WorkspaceSearchMode,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val scope = rememberCoroutineScope()
    val api = ApiClient.defaultInstance

    var query by remember { mutableStateOf("") }
    var isRegex by remember { mutableStateOf(false) }
    var caseSensitive by remember { mutableStateOf(false) }
    var isSearching by remember { mutableStateOf(false) }
    var codeHits by remember { mutableStateOf<List<CodeSearchHit>>(emptyList()) }
    var fileHits by remember { mutableStateOf<List<FileSearchHit>>(emptyList()) }
    var errorMsg by remember { mutableStateOf<String?>(null) }

    var previewTitle by remember { mutableStateOf<String?>(null) }
    var previewContent by remember { mutableStateOf<String?>(null) }
    var previewHighlightLine by remember { mutableStateOf<Int?>(null) }
    var previewLoading by remember { mutableStateOf(false) }

    fun runSearch() {
        val q = query.trim()
        if (q.isEmpty() || cascadeId.isBlank()) return
        scope.launch {
            isSearching = true
            errorMsg = null
            if (mode == WorkspaceSearchMode.CODE) {
                api?.searchWorkspaceCode(cascadeId, q, isRegex = isRegex, caseSensitive = caseSensitive)
                    ?.onSuccess { codeHits = it }
                    ?.onFailure { errorMsg = it.message }
            } else {
                api?.searchWorkspaceFiles(cascadeId, q)
                    ?.onSuccess { fileHits = it }
                    ?.onFailure { errorMsg = it.message }
            }
            isSearching = false
        }
    }

    fun openPreview(title: String, uri: String, line: Int?) {
        previewTitle = title
        previewHighlightLine = line
        previewContent = null
        previewLoading = true
        scope.launch {
            api?.fetchFileContent(uri, cascadeId)
                ?.onSuccess { previewContent = it.content }
                ?.onFailure { previewContent = "读取文件失败: %s".loc(it.message.orEmpty()) }
            previewLoading = false
        }
    }

    Column(modifier = modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            OutlinedTextField(
                value = query,
                onValueChange = { query = it },
                shape = onyxRadius.fieldShape,
                colors = onyxOutlinedTextFieldColors(),
                placeholder = {
                    Text(
                        if (mode == WorkspaceSearchMode.CODE) "输入代码关键字或正则...".loc else "输入文件名关键字...".loc,
                        fontSize = 13.sp
                    )
                },
                singleLine = true,
                modifier = Modifier.weight(1f)
            )
            Button(
                enabled = query.isNotBlank() && !isSearching,
                onClick = { runSearch() },
                shape = onyxRadius.fieldShape,
                colors = onyxPrimaryButtonColors(),
                contentPadding = PaddingValues(horizontal = 14.dp, vertical = 10.dp)
            ) {
                Text("搜索".loc, fontSize = 13.sp)
            }
        }

        if (mode == WorkspaceSearchMode.CODE) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OnyxTogglePill(
                    label = "正则 .*".loc,
                    selected = isRegex,
                    onClick = { isRegex = !isRegex }
                )
                OnyxTogglePill(
                    label = "区分大小写 Aa".loc,
                    selected = caseSensitive,
                    onClick = { caseSensitive = !caseSensitive }
                )
            }
        }

        if (isSearching) {
            Row(
                modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp),
                horizontalArrangement = Arrangement.Center,
                verticalAlignment = Alignment.CenterVertically
            ) {
                CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
                Spacer(Modifier.width(8.dp))
                Text("正在检索工作区...".loc, fontSize = 13.sp, color = colors.textSecondary)
            }
        } else if (errorMsg != null) {
            Text(errorMsg.orEmpty(), fontSize = 13.sp, color = colors.accentRed)
        } else if (mode == WorkspaceSearchMode.CODE) {
            if (codeHits.isEmpty()) {
                OnyxGroupedCard(contentPadding = PaddingValues(16.dp)) {
                    Text(
                        text = if (query.isBlank()) "输入关键词检索工作区代码".loc else "未找到匹配的代码片段".loc,
                        fontSize = 13.sp,
                        color = colors.textMuted
                    )
                }
            } else {
                OnyxGroupedCard(modifier = Modifier.fillMaxWidth().weight(1f, fill = false)) {
                    LazyColumn(modifier = Modifier.fillMaxWidth()) {
                        itemsIndexed(codeHits, key = { idx, hit -> "${hit.stableId}_$idx" }) { idx, hit ->
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { openPreview(hit.relativePath.ifBlank { hit.path }, hit.uri, hit.lineNumber) }
                                    .padding(horizontal = 14.dp, vertical = 11.dp),
                                verticalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Text(
                                        text = hit.relativePath.ifBlank { hit.path },
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        fontFamily = FontFamily.Monospace,
                                        color = colors.textPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f).padding(end = 8.dp)
                                    )
                                    OnyxMonochromeBadge(text = "L${hit.lineNumber}", monospace = true)
                                }
                                Text(
                                    text = hit.snippet.trim(),
                                    fontSize = 12.sp,
                                    fontFamily = FontFamily.Monospace,
                                    color = colors.textSecondary,
                                    maxLines = 3,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                            if (idx < codeHits.lastIndex) {
                                OnyxHairlineDivider(startIndent = 14.dp)
                            }
                        }
                    }
                }
            }
        } else {
            if (fileHits.isEmpty()) {
                OnyxGroupedCard(contentPadding = PaddingValues(16.dp)) {
                    Text(
                        text = if (query.isBlank()) "输入文件名快速定位工作区文件".loc else "未找到匹配的文件".loc,
                        fontSize = 13.sp,
                        color = colors.textMuted
                    )
                }
            } else {
                OnyxGroupedCard(modifier = Modifier.fillMaxWidth().weight(1f, fill = false)) {
                    LazyColumn(modifier = Modifier.fillMaxWidth()) {
                        itemsIndexed(fileHits, key = { idx, hit -> "${hit.path.ifBlank { hit.uri }}_$idx" }) { idx, hit ->
                            val fullPath = hit.relativePath.ifBlank { hit.path }
                            val fileName = fullPath.substringAfterLast('/')
                            val dirPath = fullPath.substringBeforeLast('/', "")
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable(enabled = !hit.isDirectory) {
                                        openPreview(fullPath, hit.uri, null)
                                    }
                                    .padding(horizontal = 14.dp, vertical = 11.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                Icon(
                                    imageVector = if (hit.isDirectory) Icons.Outlined.Folder else Icons.Outlined.Description,
                                    contentDescription = null,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(17.dp)
                                )
                                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(1.dp)) {
                                    Text(
                                        text = fileName,
                                        fontSize = 14.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = colors.textPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    if (dirPath.isNotBlank()) {
                                        Text(
                                            text = dirPath,
                                            fontSize = 11.sp,
                                            fontFamily = FontFamily.Monospace,
                                            color = colors.textMuted,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                }
                                if (!hit.isDirectory) {
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                        contentDescription = null,
                                        tint = colors.textMuted,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            }
                            if (idx < fileHits.lastIndex) {
                                OnyxHairlineDivider(startIndent = 41.dp)
                            }
                        }
                    }
                }
            }
        }
    }

    previewTitle?.let { title ->
        AlertDialog(
            onDismissRequest = { previewTitle = null },
            shape = onyxRadius.panelShape,
            containerColor = colors.surface,
            tonalElevation = 0.dp,
            titleContentColor = colors.textPrimary,
            textContentColor = colors.textSecondary,
            title = {
                Text(title, fontSize = 14.sp, fontWeight = FontWeight.Bold, fontFamily = FontFamily.Monospace, maxLines = 2, overflow = TextOverflow.Ellipsis)
            },
            text = {
                if (previewLoading) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
                        Text("正在加载文件...".loc, fontSize = 13.sp)
                    }
                } else {
                    val lines = (previewContent ?: "").lines()
                    val targetLine = previewHighlightLine
                    val startIdx = if (targetLine != null && lines.size > 160) (targetLine - 40).coerceAtLeast(0) else 0
                    val endIdx = (startIdx + 240).coerceAtMost(lines.size)
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 380.dp)
                            .verticalScroll(rememberScrollState())
                            .horizontalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        for (i in startIdx until endIdx) {
                            val lineNo = i + 1
                            val isHit = targetLine == lineNo
                            Text(
                                text = "${lineNo.toString().padStart(4)}  ${lines[i]}",
                                fontSize = 11.sp,
                                fontFamily = FontFamily.Monospace,
                                color = if (isHit) colors.accentOrange else colors.textPrimary,
                                fontWeight = if (isHit) FontWeight.Bold else FontWeight.Normal,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .background(if (isHit) colors.accentOrange.copy(alpha = 0.16f) else Color.Transparent)
                            )
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { previewTitle = null }) {
                    Text("关闭".loc, color = colors.accentIndigo)
                }
            }
        )
    }
}

// endregion

// region 5. ArtifactSnapshotsDialog

@Composable
fun ArtifactSnapshotsDialog(
    snapshots: List<ArtifactSnapshotItem>,
    onSelectSnapshot: (ArtifactSnapshotItem) -> Unit,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    var selectedIdx by remember(snapshots) { mutableIntStateOf((snapshots.size - 1).coerceAtLeast(0)) }
    val current = snapshots.getOrNull(selectedIdx)

    AlertDialog(
        onDismissRequest = onDismiss,
        shape = onyxRadius.panelShape,
        containerColor = colors.surface,
        tonalElevation = 0.dp,
        titleContentColor = colors.textPrimary,
        textContentColor = colors.textSecondary,
        title = {
            Text("历史版本快照 (%d)".loc(snapshots.size), fontSize = 16.sp, fontWeight = FontWeight.Bold)
        },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    snapshots.forEachIndexed { idx, _ ->
                        OnyxTogglePill(
                            label = "v${idx + 1}",
                            selected = idx == selectedIdx,
                            onClick = { selectedIdx = idx }
                        )
                    }
                }
                if (current != null) {
                    current.lastEdited?.takeIf { it.isNotBlank() }?.let {
                        Text(it, fontSize = 11.sp, style = OnyxType.tabular, color = colors.textMuted)
                    }
                    current.summary?.takeIf { it.isNotBlank() }?.let {
                        Text(it, fontSize = 12.sp, color = colors.textSecondary)
                    }
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 300.dp)
                            .clip(onyxRadius.fieldShape)
                            .background(colors.background)
                            .padding(10.dp)
                            .verticalScroll(rememberScrollState())
                    ) {
                        MarkdownContentView(content = current.content)
                    }
                }
            }
        },
        confirmButton = {
            if (current != null) {
                TextButton(onClick = { onSelectSnapshot(current); onDismiss() }) {
                    Text("在当前视图查看".loc, color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
                }
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("关闭".loc, color = colors.textSecondary)
            }
        }
    )
}

// endregion

// region 6. RemoteSshSection (Embedded inside NewConversationSheet)

@Composable
fun RemoteSshSection(
    onConnected: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val scope = rememberCoroutineScope()
    val api = ApiClient.defaultInstance

    var remotes by remember { mutableStateOf<List<RemoteHostDescriptor>>(emptyList()) }
    var connectedIds by remember { mutableStateOf<Set<String>>(emptySet()) }
    var isLoading by remember { mutableStateOf(false) }
    var activeJob by remember { mutableStateOf<RemoteConnectJob?>(null) }
    var promptInput by remember { mutableStateOf("") }
    var showAddHostDialog by remember { mutableStateOf(false) }
    var newName by remember { mutableStateOf("") }
    var newHost by remember { mutableStateOf("") }
    var newUser by remember { mutableStateOf("") }
    var newPort by remember { mutableStateOf("22") }
    var statusNotice by remember { mutableStateOf<String?>(null) }

    fun refreshRemotes() {
        scope.launch {
            isLoading = true
            api?.fetchRemotes()?.onSuccess { resp ->
                remotes = resp.remotes
                connectedIds = resp.connected.mapTo(HashSet()) { it.stableId }
            }
            isLoading = false
        }
    }

    LaunchedEffect(Unit) {
        refreshRemotes()
    }

    // Poll active SSH connection job while connecting/prompt
    LaunchedEffect(activeJob?.jobId) {
        promptInput = ""
        val jid = activeJob?.jobId ?: return@LaunchedEffect
        while (isActive) {
            val cur = activeJob ?: break
            if (cur.done || cur.status == "connected" || cur.status == "error") break
            delay(900)
            api?.fetchRemoteConnectStatus(jid)?.onSuccess { resp ->
                resp.job?.let { updated ->
                    activeJob = updated
                    if (updated.status == "connected") {
                        statusNotice = "已连接远程主机：%s".loc(updated.name ?: updated.remoteId.orEmpty())
                        refreshRemotes()
                        onConnected()
                    }
                }
            }
        }
    }

    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        OnyxSectionHeader(
            title = "SSH 远端主机".loc,
            trailing = {
                OnyxOutlineActionButton(
                    label = "+ 添加主机".loc,
                    compact = true,
                    onClick = { showAddHostDialog = true }
                )
            }
        )

        statusNotice?.let {
            Text(it, fontSize = 12.sp, color = colors.accentGreen, modifier = Modifier.padding(horizontal = 4.dp))
        }

        if (isLoading && remotes.isEmpty()) {
            OnyxGroupedCard(contentPadding = PaddingValues(vertical = 14.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.Center
                ) {
                    CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
                }
            }
        } else if (remotes.isEmpty()) {
            OnyxGroupedCard(contentPadding = PaddingValues(horizontal = 14.dp, vertical = 12.dp)) {
                Text(
                    text = "暂未配置 SSH 远端主机，可点击「+ 添加主机」连接远端工作区。".loc,
                    fontSize = 12.sp,
                    lineHeight = 17.sp,
                    color = colors.textMuted
                )
            }
        } else {
            OnyxGroupedCard {
                remotes.forEachIndexed { idx, remote ->
                    val isConnected = connectedIds.contains(remote.stableId)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                val hop = remote.remoteMultiHop?.hops?.firstOrNull()
                                scope.launch {
                                    api?.connectRemoteHost(
                                        name = remote.displayName,
                                        host = hop?.host,
                                        user = hop?.user,
                                        port = hop?.port,
                                        remoteId = remote.remoteId
                                    )?.onSuccess { resp ->
                                        activeJob = resp.job
                                    }?.onFailure { err ->
                                        statusNotice = "连接失败: %s".loc(err.message.orEmpty())
                                    }
                                }
                            }
                            .padding(horizontal = 14.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.Dns,
                            contentDescription = null,
                            tint = colors.textPrimary,
                            modifier = Modifier.size(19.dp)
                        )
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Text(
                                    text = remote.displayName,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                                if (isConnected) {
                                    Box(
                                        modifier = Modifier
                                            .size(6.dp)
                                            .clip(CircleShape)
                                            .background(colors.accentGreen)
                                    )
                                    Text(
                                        text = "已连接".loc,
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = colors.accentGreen,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }
                            if (remote.hostSummary.isNotBlank()) {
                                Text(
                                    text = remote.hostSummary,
                                    fontSize = 11.sp,
                                    fontFamily = FontFamily.Monospace,
                                    color = colors.textMuted,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                        if (isConnected) {
                            OnyxOutlineActionButton(
                                label = "断开".loc,
                                compact = true,
                                contentColor = colors.accentOrange,
                                onClick = {
                                    scope.launch {
                                        api?.disconnectRemoteHost(remote.remoteId ?: remote.stableId, remote.name)
                                        refreshRemotes()
                                    }
                                }
                            )
                        } else {
                            OnyxOutlineActionButton(
                                label = "连接".loc,
                                compact = true,
                                onClick = {
                                    val hop = remote.remoteMultiHop?.hops?.firstOrNull()
                                    scope.launch {
                                        api?.connectRemoteHost(
                                            name = remote.displayName,
                                            host = hop?.host,
                                            user = hop?.user,
                                            port = hop?.port,
                                            remoteId = remote.remoteId
                                        )?.onSuccess { resp ->
                                            activeJob = resp.job
                                        }?.onFailure { err ->
                                            statusNotice = "连接失败: %s".loc(err.message.orEmpty())
                                        }
                                    }
                                }
                            )
                        }
                    }
                    if (idx < remotes.lastIndex) {
                        OnyxHairlineDivider(startIndent = 45.dp)
                    }
                }
            }
        }
    }

    // Active SSH Connect / Interactive Prompt Dialog
    activeJob?.let { job ->
        AlertDialog(
            onDismissRequest = {
                if (job.done || job.status == "error" || job.status == "connected") {
                    promptInput = ""
                    activeJob = null
                }
            },
            shape = onyxRadius.panelShape,
            containerColor = colors.surface,
            tonalElevation = 0.dp,
            titleContentColor = colors.textPrimary,
            textContentColor = colors.textSecondary,
            title = {
                Text(
                    text = "SSH 连接 · %s".loc(job.name ?: job.remoteId.orEmpty()),
                    fontSize = 16.sp,
                    fontWeight = FontWeight.Bold
                )
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    when (job.status) {
                        "prompt" -> {
                            val promptMsg = job.prompt?.message?.ifBlank { "请输入认证信息".loc } ?: "请输入认证信息".loc
                            val isSecretPrompt = (job.prompt?.isSecret == true) ||
                                Regex("password|passphrase|token|secret|密码|口令", RegexOption.IGNORE_CASE).containsMatchIn(promptMsg)
                            var passwordVisible by remember(job.jobId, promptMsg) { mutableStateOf(false) }
                            Text(
                                text = promptMsg,
                                fontSize = 13.sp,
                                color = colors.textPrimary
                            )
                            OutlinedTextField(
                                value = promptInput,
                                onValueChange = { promptInput = it },
                                singleLine = true,
                                shape = onyxRadius.fieldShape,
                                colors = onyxOutlinedTextFieldColors(),
                                visualTransformation = if (isSecretPrompt && !passwordVisible) PasswordVisualTransformation() else VisualTransformation.None,
                                placeholder = { Text(if (isSecretPrompt) "密码 / 密钥口令".loc else "输入回复...".loc) },
                                trailingIcon = if (isSecretPrompt) {
                                    {
                                        IconButton(onClick = { passwordVisible = !passwordVisible }) {
                                            Icon(
                                                imageVector = if (passwordVisible) Icons.Default.VisibilityOff else Icons.Default.Visibility,
                                                contentDescription = if (passwordVisible) "隐藏密码".loc else "显示密码".loc,
                                                tint = colors.textSecondary,
                                                modifier = Modifier.size(18.dp)
                                            )
                                        }
                                    }
                                } else null,
                                modifier = Modifier.fillMaxWidth()
                            )
                            if (isSecretPrompt) {
                                Text(
                                    text = "凭据仅用于当前会话握手，不会以明文形式写入本地磁盘。".loc,
                                    fontSize = 11.sp,
                                    color = colors.textMuted
                                )
                            }
                        }
                        "connected" -> {
                            Text("连接成功，工作区已同步。".loc, fontSize = 13.sp, color = colors.accentGreen)
                        }
                        "error" -> {
                            Text(job.error ?: "SSH 连接失败".loc, fontSize = 13.sp, color = colors.accentRed)
                        }
                        else -> {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
                                Text(job.message?.ifBlank { "正在建立 SSH 隧道...".loc } ?: "正在建立 SSH 隧道...".loc, fontSize = 13.sp)
                            }
                        }
                    }
                }
            },
            confirmButton = {
                if (job.status == "prompt") {
                    Button(
                        shape = onyxRadius.fieldShape,
                        colors = onyxPrimaryButtonColors(),
                        onClick = {
                            val ans = promptInput
                            promptInput = ""
                            scope.launch {
                                api?.respondRemotePrompt(job.jobId, ans)
                                activeJob = job.copy(status = "connecting", message = "正在校验...".loc)
                            }
                        }
                    ) { Text("提交".loc) }
                } else {
                    TextButton(onClick = {
                        promptInput = ""
                        activeJob = null
                    }) {
                        Text("关闭".loc, color = colors.accentIndigo)
                    }
                }
            },
            dismissButton = {
                if (job.status == "prompt") {
                    TextButton(onClick = {
                        promptInput = ""
                        activeJob = null
                    }) {
                        Text("取消".loc, color = colors.textSecondary)
                    }
                }
            }
        )
    }

    // Add SSH Host Dialog
    if (showAddHostDialog) {
        AlertDialog(
            onDismissRequest = { showAddHostDialog = false },
            shape = onyxRadius.panelShape,
            containerColor = colors.surface,
            tonalElevation = 0.dp,
            titleContentColor = colors.textPrimary,
            textContentColor = colors.textSecondary,
            title = { Text("添加 SSH 远端主机".loc, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(value = newName, onValueChange = { newName = it }, label = { Text("主机名称".loc) }, singleLine = true, shape = onyxRadius.fieldShape, colors = onyxOutlinedTextFieldColors(), modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(value = newHost, onValueChange = { newHost = it }, label = { Text("主机地址 (IP / 域名)".loc) }, singleLine = true, shape = onyxRadius.fieldShape, colors = onyxOutlinedTextFieldColors(), modifier = Modifier.fillMaxWidth())
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(value = newUser, onValueChange = { newUser = it }, label = { Text("用户名".loc) }, singleLine = true, shape = onyxRadius.fieldShape, colors = onyxOutlinedTextFieldColors(), modifier = Modifier.weight(1f))
                        OutlinedTextField(value = newPort, onValueChange = { newPort = it }, label = { Text("端口".loc) }, singleLine = true, shape = onyxRadius.fieldShape, colors = onyxOutlinedTextFieldColors(), modifier = Modifier.width(90.dp))
                    }
                }
            },
            confirmButton = {
                Button(
                    enabled = newHost.isNotBlank(),
                    shape = onyxRadius.fieldShape,
                    colors = onyxPrimaryButtonColors(),
                    onClick = {
                        val h = newHost.trim()
                        val n = newName.trim().ifBlank { h }
                        val u = newUser.trim().ifBlank { null }
                        val p = newPort.trim().toIntOrNull() ?: 22
                        showAddHostDialog = false
                        newName = ""; newHost = ""; newUser = ""; newPort = "22"
                        scope.launch {
                            api?.saveRemoteHost(n, h, u, p)?.onSuccess { refreshRemotes() }
                        }
                    }
                ) { Text("保存".loc) }
            },
            dismissButton = {
                TextButton(onClick = { showAddHostDialog = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }
}

// endregion
