package com.antigravity.mobile.ui

import android.content.ClipboardManager
import android.content.Context
import android.webkit.CookieManager
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ChevronRight
import androidx.compose.material.icons.outlined.CleaningServices
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.DesktopMac
import androidx.compose.material.icons.outlined.PhotoLibrary
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.SwapHoriz
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideOutVertically
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import com.antigravity.mobile.BackgroundChannelCapability
import com.antigravity.mobile.BackgroundEventsPolicy
import com.antigravity.mobile.BuildConfig
import com.antigravity.mobile.data.EndpointFailoverTracker
import com.antigravity.mobile.data.GatewayUiState
import com.antigravity.mobile.data.PairingLinkParser
import com.antigravity.mobile.data.ParsedPairingLink
import java.net.URI
import java.util.UUID
import kotlinx.coroutines.delay

internal data class NativeFloatingToastData(
    val id: String = UUID.randomUUID().toString(),
    val message: String,
    val isError: Boolean
)

@Composable
internal fun NativeTopFloatingToastHost(
    toast: NativeFloatingToastData?,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier
) {
    var lastToast by remember { mutableStateOf(toast) }
    LaunchedEffect(toast?.id) {
        if (toast != null) {
            lastToast = toast
            delay(3_000L)
            onDismiss()
        }
    }

    AnimatedVisibility(
        visible = toast != null,
        modifier = modifier.fillMaxWidth().zIndex(99f),
        exit = slideOutVertically { -it } + fadeOut()
    ) {
        val shown = toast ?: lastToast ?: return@AnimatedVisibility
        NativeTopFloatingToast(shown, onDismiss)
    }
}

@Composable
private fun NativeTopFloatingToast(toast: NativeFloatingToastData, onDismiss: () -> Unit) {
    val bgColor = if (toast.isError) Color(0xFFB91C1C) else Color(0xFF15803D)
    val borderColor = if (toast.isError) Color(0xFFDC2626) else Color(0xFF16A34A)

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = 12.dp, start = 16.dp, end = 16.dp),
        contentAlignment = Alignment.TopCenter
    ) {
        Surface(
            onClick = onDismiss,
            shape = RoundedCornerShape(12.dp),
            color = bgColor,
            border = BorderStroke(1.dp, borderColor),
            modifier = Modifier
                .widthIn(max = 460.dp)
                .shadow(8.dp, RoundedCornerShape(12.dp))
        ) {
            Text(
                text = toast.message,
                color = Color.White,
                fontSize = 13.sp,
                fontWeight = FontWeight.Medium,
                lineHeight = 18.sp,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp)
            )
        }
    }
}

private fun describeActiveBackgroundCapabilityNotice(baseUrl: String?): String? {
    val origin = EndpointFailoverTracker.extractOriginBaseUrl(baseUrl) ?: return null
    val host = runCatching { URI(origin).host?.trim('[', ']') }.getOrNull().orEmpty()
    if (host.isEmpty()) return null
    val cookie = runCatching { CookieManager.getInstance().getCookie(origin) }.getOrNull()
    return when (
        BackgroundEventsPolicy.describeCapability(
            distributionChannel = BuildConfig.DISTRIBUTION_CHANNEL,
            host = host,
            origin = origin,
            cookie = cookie
        )
    ) {
        BackgroundChannelCapability.FOREGROUND_WS_SUPPORTED -> null
        BackgroundChannelCapability.UNSUPPORTED_PURE_RELAY_E2EE_ONLY ->
            "纯 E2EE 中继线路：后台明文事件通道不可用，仅前台加密工作台生效"
        BackgroundChannelCapability.BLOCKED_UPGRADE_REQUIRED ->
            "当前中继要求加密升级 (426)：后台事件监听已自动挂起"
        BackgroundChannelCapability.REQUIRES_WEB_SESSION_COOKIE ->
            "公网网关待完成网页会话认证后启用后台事件通知"
        BackgroundChannelCapability.BLOCKED_AUTH_TERMINAL ->
            "网页会话凭据已失效，重新配对或登录前后台重连已暂停"
    }
}

@Composable
fun GatewaySetupScreen(
    state: GatewayUiState,
    isModal: Boolean,
    onOpenScanner: () -> Unit,
    onPickQrPhoto: () -> Unit,
    onConnectParsed: (ParsedPairingLink) -> Unit,
    onSelectProfile: (String) -> Unit,
    onRemoveProfile: (String) -> Unit,
    onReload: () -> Unit,
    onSwitchFallback: (String) -> Unit,
    onClearCache: () -> Unit,
    onDismiss: (() -> Unit)?
) {
    val context = LocalContext.current
    val colors = MaterialTheme.colorScheme
    val schemeSep = ":" + "//"
    val placeholderHint = "agy${schemeSep}pair?... 或 https${schemeSep}... 或 192.168.1.10:58900"
    val invalidAddressMsg = "无法解析该地址，请输入 agy${schemeSep}pair 链接或 http(s)${schemeSep} 网关地址"

    var addressInput by remember { mutableStateOf("") }
    var pairCodeInput by remember { mutableStateOf("") }
    var activeToast by remember { mutableStateOf<NativeFloatingToastData?>(null) }
    var cacheCleared by remember { mutableStateOf(false) }

    fun showToast(message: String, isError: Boolean) {
        activeToast = NativeFloatingToastData(message = message, isError = isError)
    }

    fun submitManualConnect() {
        val parsed = PairingLinkParser.parse(addressInput, overrideCode = pairCodeInput)
        if (parsed == null) {
            showToast(invalidAddressMsg, isError = true)
            return
        }
        activeToast = null
        addressInput = ""
        pairCodeInput = ""
        onConnectParsed(parsed)
    }

    val activeCapabilityNotice = remember(state.currentBaseUrl, state.reloadNonce) {
        describeActiveBackgroundCapabilityNotice(state.currentBaseUrl)
    }
    LaunchedEffect(activeCapabilityNotice) {
        if (!activeCapabilityNotice.isNullOrEmpty()) showToast(activeCapabilityNotice, isError = true)
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(colors.background)
            .windowInsetsPadding(WindowInsets.systemBars.union(WindowInsets.displayCutout).union(WindowInsets.ime)),
        contentAlignment = Alignment.TopCenter
    ) {
        Column(
            modifier = Modifier
                .widthIn(max = 560.dp)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp, vertical = 20.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp)
        ) {
            // Header
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(36.dp)
                            .clip(RoundedCornerShape(10.dp))
                            .background(colors.primary),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.DesktopMac,
                            contentDescription = null,
                            tint = colors.onPrimary,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                    Column {
                        Text(
                            text = "AnGe-Gravity",
                            fontSize = 20.sp,
                            fontWeight = FontWeight.Bold,
                            color = colors.onBackground
                        )
                        Text(
                            text = "桌面端工作台 · 原生客户端",
                            fontSize = 12.sp,
                            color = colors.onSurfaceVariant
                        )
                    }
                }

                if (isModal && onDismiss != null) {
                    IconButton(onClick = onDismiss) {
                        Icon(
                            imageVector = Icons.Outlined.Close,
                            contentDescription = "关闭",
                            tint = colors.onBackground
                        )
                    }
                }
            }

            Text(
                text = "扫码或输入电脑网关地址，直接以原生全屏模式运行完整 Desktop PWA 工作台。",
                fontSize = 13.sp,
                lineHeight = 19.sp,
                color = colors.onSurfaceVariant
            )

            // Primary QR Scan CTA + Photo QR Import
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Surface(
                    onClick = {
                        activeToast = null
                        onOpenScanner()
                    },
                    shape = RoundedCornerShape(16.dp),
                    color = colors.primary,
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(62.dp)
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(horizontal = 14.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Box(
                            modifier = Modifier
                                .size(38.dp)
                                .clip(RoundedCornerShape(8.dp))
                                .background(colors.onPrimary.copy(alpha = 0.12f)),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.QrCodeScanner,
                                contentDescription = null,
                                tint = colors.onPrimary,
                                modifier = Modifier.size(20.dp)
                            )
                        }
                        Spacer(Modifier.width(12.dp))
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = "扫描配对二维码",
                                fontSize = 15.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = colors.onPrimary
                            )
                            Text(
                                text = "识别电脑端 aggy pair 二维码",
                                fontSize = 12.sp,
                                color = colors.onPrimary.copy(alpha = 0.72f)
                            )
                        }
                        Icon(
                            imageVector = Icons.Outlined.ChevronRight,
                            contentDescription = null,
                            tint = colors.onPrimary.copy(alpha = 0.7f),
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }

                Surface(
                    onClick = {
                        activeToast = null
                        onPickQrPhoto()
                    },
                    shape = RoundedCornerShape(12.dp),
                    color = colors.surface,
                    border = BorderStroke(1.dp, colors.outline),
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(44.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxSize(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.Center
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.PhotoLibrary,
                            contentDescription = null,
                            tint = colors.onSurface,
                            modifier = Modifier.size(17.dp)
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = "从相册识别二维码",
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Medium,
                            color = colors.onSurface
                        )
                    }
                }
            }

            // Manual connect card
            Surface(
                shape = RoundedCornerShape(16.dp),
                color = colors.surface,
                border = BorderStroke(1.dp, colors.outline),
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(
                    modifier = Modifier.padding(16.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "连接网关地址",
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.onSurface
                        )
                        TextButton(
                            onClick = {
                                val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                                val pasted = cm?.primaryClip?.getItemAt(0)?.coerceToText(context)?.toString()?.trim()
                                if (!pasted.isNullOrEmpty()) {
                                    addressInput = pasted
                                    showToast("已粘贴剪贴板地址", isError = false)
                                } else {
                                    showToast("剪贴板中没有可用内容", isError = true)
                                }
                            }
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.ContentPaste,
                                contentDescription = null,
                                tint = colors.secondary,
                                modifier = Modifier.size(15.dp)
                            )
                            Spacer(Modifier.width(4.dp))
                            Text("粘贴", fontSize = 12.sp, color = colors.secondary)
                        }
                    }

                    OutlinedTextField(
                        value = addressInput,
                        onValueChange = { addressInput = it },
                        label = { Text("配对链接或地址", fontSize = 12.sp) },
                        placeholder = {
                            Text(
                                placeholderHint,
                                fontSize = 13.sp,
                                fontFamily = FontFamily.Monospace
                            )
                        },
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(
                            keyboardType = KeyboardType.Uri,
                            imeAction = ImeAction.Next
                        ),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedBorderColor = colors.secondary,
                            unfocusedBorderColor = colors.outline,
                            focusedLabelColor = colors.secondary
                        ),
                        shape = RoundedCornerShape(10.dp),
                        modifier = Modifier.fillMaxWidth()
                    )

                    OutlinedTextField(
                        value = pairCodeInput,
                        onValueChange = { pairCodeInput = it },
                        label = { Text("配对码（选填）", fontSize = 12.sp) },
                        placeholder = {
                            Text("已配对的网关可留空", fontSize = 13.sp)
                        },
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                        keyboardActions = KeyboardActions(onDone = { submitManualConnect() }),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedBorderColor = colors.secondary,
                            unfocusedBorderColor = colors.outline,
                            focusedLabelColor = colors.secondary
                        ),
                        shape = RoundedCornerShape(10.dp),
                        modifier = Modifier.fillMaxWidth()
                    )

                    Button(
                        onClick = { submitManualConnect() },
                        enabled = addressInput.trim().isNotEmpty(),
                        shape = RoundedCornerShape(10.dp),
                        colors = ButtonDefaults.buttonColors(
                            containerColor = colors.secondary,
                            contentColor = Color.White
                        ),
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(44.dp)
                    ) {
                        Text("进入工作台", fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                    }
                }
            }

            // Saved hosts
            if (state.profiles.isNotEmpty()) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = "已保存的主机",
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = 2.dp)
                    )

                    Surface(
                        shape = RoundedCornerShape(16.dp),
                        color = colors.surface,
                        border = BorderStroke(1.dp, colors.outline),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Column {
                            state.profiles.forEachIndexed { index, profile ->
                                val isActive = profile.id == state.activeProfileId
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clickable { onSelectProfile(profile.id) }
                                        .padding(horizontal = 14.dp, vertical = 12.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(8.dp)
                                            .clip(CircleShape)
                                            .background(if (isActive) colors.secondary else colors.outline)
                                    )
                                    Spacer(Modifier.width(12.dp))
                                    Column(modifier = Modifier.weight(1f)) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                                        ) {
                                            Text(
                                                text = profile.name,
                                                fontSize = 14.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                color = colors.onSurface,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                            if (isActive) {
                                                Box(
                                                    modifier = Modifier
                                                        .clip(RoundedCornerShape(999.dp))
                                                        .background(colors.secondary.copy(alpha = 0.14f))
                                                        .padding(horizontal = 6.dp, vertical = 2.dp)
                                                ) {
                                                    Text(
                                                        text = "当前",
                                                        fontSize = 10.sp,
                                                        fontWeight = FontWeight.SemiBold,
                                                        color = colors.secondary
                                                    )
                                                }
                                            }
                                        }
                                        Text(
                                            text = profile.primaryUrl,
                                            fontSize = 12.sp,
                                            fontFamily = FontFamily.Monospace,
                                            color = colors.onSurfaceVariant,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        if (!profile.fallbackUrl.isNullOrBlank()) {
                                            Text(
                                                text = "备用：${profile.fallbackUrl}",
                                                fontSize = 11.sp,
                                                fontFamily = FontFamily.Monospace,
                                                color = colors.onSurfaceVariant.copy(alpha = 0.78f),
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                    }
                                    IconButton(onClick = { onRemoveProfile(profile.id) }) {
                                        Icon(
                                            imageVector = Icons.Outlined.DeleteOutline,
                                            contentDescription = "删除主机",
                                            tint = colors.onSurfaceVariant,
                                            modifier = Modifier.size(18.dp)
                                        )
                                    }
                                }
                                if (index < state.profiles.lastIndex) {
                                    HorizontalDivider(
                                        modifier = Modifier.padding(start = 34.dp),
                                        color = colors.outline
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // Utilities when invoked from active workbench
            if (isModal && state.activeProfile != null) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = "工作台维护",
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = 2.dp)
                    )
                    Surface(
                        shape = RoundedCornerShape(16.dp),
                        color = colors.surface,
                        border = BorderStroke(1.dp, colors.outline),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Column {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { onReload() }
                                    .padding(horizontal = 14.dp, vertical = 13.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.Refresh,
                                    contentDescription = null,
                                    tint = colors.onSurface,
                                    modifier = Modifier.size(18.dp)
                                )
                                Spacer(Modifier.width(12.dp))
                                Text(
                                    text = "重新加载桌面工作台",
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = colors.onSurface
                                )
                            }

                            val nextFallback = state.nextFallbackEndpoint()
                            if (nextFallback != null) {
                                HorizontalDivider(
                                    modifier = Modifier.padding(start = 44.dp),
                                    color = colors.outline
                                )
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clickable { onSwitchFallback(nextFallback) }
                                        .padding(horizontal = 14.dp, vertical = 12.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.SwapHoriz,
                                        contentDescription = null,
                                        tint = colors.secondary,
                                        modifier = Modifier.size(18.dp)
                                    )
                                    Spacer(Modifier.width(12.dp))
                                    Column {
                                        Text(
                                            text = "切换到备用线路",
                                            fontSize = 14.sp,
                                            fontWeight = FontWeight.Medium,
                                            color = colors.onSurface
                                        )
                                        Text(
                                            text = nextFallback,
                                            fontSize = 11.sp,
                                            fontFamily = FontFamily.Monospace,
                                            color = colors.onSurfaceVariant,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                }
                            }

                            HorizontalDivider(
                                modifier = Modifier.padding(start = 44.dp),
                                color = colors.outline
                            )

                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        cacheCleared = true
                                        showToast("已清理静态资源缓存", isError = false)
                                        onClearCache()
                                    }
                                    .padding(horizontal = 14.dp, vertical = 13.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.CleaningServices,
                                    contentDescription = null,
                                    tint = if (cacheCleared) colors.secondary else colors.onSurfaceVariant,
                                    modifier = Modifier.size(18.dp)
                                )
                                Spacer(Modifier.width(12.dp))
                                Text(
                                    text = if (cacheCleared) "已清理静态资源缓存" else "清理静态资源缓存（保留登录态）",
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = if (cacheCleared) colors.secondary else colors.onSurface
                                )
                            }
                        }
                    }
                }
            }
        }

        NativeTopFloatingToastHost(
            toast = activeToast,
            onDismiss = { activeToast = null },
            modifier = Modifier.align(Alignment.TopCenter)
        )
    }
}
