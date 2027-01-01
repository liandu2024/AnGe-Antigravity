package com.antigravity.mobile.ui

import android.content.ClipboardManager
import android.content.Context
import android.webkit.CookieManager
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideOutVertically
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
import androidx.compose.material.icons.outlined.CleaningServices
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.GridView
import androidx.compose.material.icons.outlined.PersonOutline
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.SwapHoriz
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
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
import com.antigravity.mobile.data.GatewayProbeResult
import com.antigravity.mobile.data.GatewayProber
import com.antigravity.mobile.data.GatewayUiState
import com.antigravity.mobile.data.PairingLinkParser
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import java.util.UUID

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
    val cookie = runCatching { CookieManager.getInstance().getCookie(origin) }.getOrNull()
    return when (BackgroundEventsPolicy.describeCapability(origin = origin, cookie = cookie)) {
        BackgroundChannelCapability.FOREGROUND_WS_SUPPORTED -> null
        BackgroundChannelCapability.REQUIRES_WEB_SESSION_COOKIE ->
            "完成账号登录后将自动启用后台任务提醒"
        BackgroundChannelCapability.BLOCKED_AUTH_TERMINAL ->
            "当前登录会话已失效，请重新登录以恢复后台任务提醒"
    }
}

@Composable
fun GatewaySetupScreen(
    state: GatewayUiState,
    isModal: Boolean,
    onConnectHost: (primaryUrl: String, fallbackUrl: String?, name: String?, gatewayId: String?, verified: Boolean) -> Unit,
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
    val placeholderHint = "https${schemeSep}agy.example.com 或 192.168.1.50:58900"
    val fallbackPlaceholder = "http${schemeSep}192.168.1.50:58900"
    val positiveGreen = Color(0xFF15803D)

    var addressInput by remember { mutableStateOf("") }
    var fallbackInput by remember { mutableStateOf("") }
    var isProbing by remember { mutableStateOf(false) }
    var probeResult by remember { mutableStateOf<GatewayProbeResult?>(null) }
    var activeToast by remember { mutableStateOf<NativeFloatingToastData?>(null) }
    var cacheCleared by remember { mutableStateOf(false) }

    fun showToast(message: String, isError: Boolean) {
        activeToast = NativeFloatingToastData(message = message, isError = isError)
    }

    LaunchedEffect(addressInput) {
        val trimmed = addressInput.trim()
        val parsed = PairingLinkParser.parseGatewayUrl(trimmed)
        if (parsed == null) {
            isProbing = false
            probeResult = null
            return@LaunchedEffect
        }
        delay(450L)
        isProbing = true
        val res = withContext(Dispatchers.IO) {
            GatewayProber.probe(parsed.primaryUrl)
        }
        isProbing = false
        probeResult = res
    }

    fun submitConnect() {
        val trimmedPrimary = addressInput.trim()
        if (PairingLinkParser.isRetiredPairingScheme(trimmedPrimary)) {
            showToast("二维码配对已在 v2.0 下线，请输入 http(s) 网关地址或局域网 IP", isError = true)
            return
        }
        val parsed = PairingLinkParser.parseGatewayUrl(trimmedPrimary)
        if (parsed == null) {
            showToast("无法解析该网关地址，请输入 https${schemeSep} 域名或局域网 IP:端口", isError = true)
            return
        }
        val trimmedFallback = fallbackInput.trim()
        var resolvedFallback: String? = null
        if (trimmedFallback.isNotEmpty()) {
            val parsedFallback = PairingLinkParser.parseGatewayUrl(trimmedFallback)
            if (parsedFallback == null) {
                showToast("备用地址格式无效，请检查后重试", isError = true)
                return
            }
            resolvedFallback = parsedFallback.primaryUrl
        }
        val currentProbe = probeResult
        if (currentProbe != null && currentProbe.baseUrl == parsed.primaryUrl && currentProbe.isLegacyV1) {
            showToast("检测到旧版 v1 网关，请先升级电脑端 aggy 至 v2.0.0+", isError = true)
            return
        }
        val matchedProbe = currentProbe?.takeIf { it.baseUrl == parsed.primaryUrl && it.isAccountsV2 }
        activeToast = null
        addressInput = ""
        fallbackInput = ""
        probeResult = null
        onConnectHost(
            parsed.primaryUrl,
            resolvedFallback,
            matchedProbe?.gatewayName ?: parsed.name,
            matchedProbe?.gatewayId ?: parsed.gatewayId,
            matchedProbe?.gatewayId != null
        )
    }

    val activeCapabilityNotice = remember(state.currentBaseUrl, state.reloadNonce) {
        if (isModal) describeActiveBackgroundCapabilityNotice(state.currentBaseUrl) else null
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
                .widthIn(max = 480.dp)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 24.dp),
            verticalArrangement = Arrangement.spacedBy(24.dp)
        ) {
            // 1. Header
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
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
                                .size(44.dp)
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.primary),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.GridView,
                                contentDescription = null,
                                tint = colors.onPrimary,
                                modifier = Modifier.size(22.dp)
                            )
                        }
                        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Text(
                                    text = "AnGe-Gravity",
                                    fontSize = 22.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.onBackground
                                )
                                Surface(
                                    shape = RoundedCornerShape(6.dp),
                                    color = colors.surfaceVariant,
                                    border = BorderStroke(1.dp, colors.outline)
                                ) {
                                    Text(
                                        text = "v${BuildConfig.VERSION_NAME}",
                                        fontSize = 11.sp,
                                        fontFamily = FontFamily.Monospace,
                                        color = colors.onSurfaceVariant,
                                        modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp)
                                    )
                                }
                            }
                            Text(
                                text = "多用户移动工作台",
                                fontSize = 13.sp,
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
                    text = "输入电脑或服务器网关地址，连接后直接通过账号密码或 OIDC 登录。",
                    fontSize = 13.sp,
                    lineHeight = 19.sp,
                    color = colors.onSurfaceVariant
                )
            }

            // 2. Primary Card — 连接新主机
            Surface(
                shape = RoundedCornerShape(14.dp),
                color = colors.surface,
                border = BorderStroke(1.dp, colors.outline),
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(
                    modifier = Modifier.padding(16.dp),
                    verticalArrangement = Arrangement.spacedBy(16.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "连接新主机",
                            fontSize = 17.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.onSurface
                        )
                        OutlinedButton(
                            onClick = {
                                val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                                val pasted = cm?.primaryClip?.getItemAt(0)?.coerceToText(context)?.toString()?.trim()
                                if (pasted.isNullOrEmpty()) {
                                    showToast("剪贴板中没有可用内容", isError = true)
                                } else if (PairingLinkParser.isRetiredPairingScheme(pasted)) {
                                    showToast("旧版二维码配对链接已在 v2.0 下线，请粘贴 http(s) 网关地址", isError = true)
                                } else {
                                    addressInput = pasted
                                    showToast("已粘贴剪贴板地址", isError = false)
                                }
                            },
                            shape = RoundedCornerShape(10.dp),
                            border = BorderStroke(1.dp, colors.outline),
                            modifier = Modifier.height(36.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.ContentPaste,
                                contentDescription = null,
                                tint = colors.onSurfaceVariant,
                                modifier = Modifier.size(15.dp)
                            )
                            Spacer(Modifier.width(4.dp))
                            Text("粘贴", fontSize = 12.sp, color = colors.onSurfaceVariant)
                        }
                    }

                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        OutlinedTextField(
                            value = addressInput,
                            onValueChange = { addressInput = it },
                            label = { Text("网关地址", fontSize = 12.sp) },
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

                        if (isProbing) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                modifier = Modifier.padding(top = 2.dp)
                            ) {
                                CircularProgressIndicator(
                                    strokeWidth = 1.5.dp,
                                    color = colors.secondary,
                                    modifier = Modifier.size(12.dp)
                                )
                                Text(
                                    text = "正在探测网关状态…",
                                    fontSize = 12.sp,
                                    color = colors.onSurfaceVariant
                                )
                            }
                        } else if (probeResult != null) {
                            val probe = probeResult!!
                            val ok = probe.reachable && probe.isAccountsV2
                            val tone = if (ok) positiveGreen else colors.error
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                modifier = Modifier.padding(top = 2.dp)
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(7.dp)
                                        .clip(CircleShape)
                                        .background(tone)
                                )
                                Text(
                                    text = probe.statusSummary,
                                    fontSize = 12.sp,
                                    color = tone,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }

                    OutlinedTextField(
                        value = fallbackInput,
                        onValueChange = { fallbackInput = it },
                        label = { Text("备用地址（选填）", fontSize = 12.sp) },
                        placeholder = {
                            Text(
                                fallbackPlaceholder,
                                fontSize = 13.sp,
                                fontFamily = FontFamily.Monospace
                            )
                        },
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(
                            keyboardType = KeyboardType.Uri,
                            imeAction = ImeAction.Done
                        ),
                        keyboardActions = KeyboardActions(onDone = { submitConnect() }),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedBorderColor = colors.secondary,
                            unfocusedBorderColor = colors.outline,
                            focusedLabelColor = colors.secondary
                        ),
                        shape = RoundedCornerShape(10.dp),
                        modifier = Modifier.fillMaxWidth()
                    )

                    Button(
                        onClick = { submitConnect() },
                        enabled = addressInput.trim().isNotEmpty(),
                        shape = RoundedCornerShape(10.dp),
                        colors = ButtonDefaults.buttonColors(
                            containerColor = colors.secondary,
                            contentColor = colors.onSecondary
                        ),
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(48.dp)
                    ) {
                        Text("连接并进入登录", fontSize = 15.sp, fontWeight = FontWeight.Medium)
                    }
                }
            }

            // 3. Saved hosts
            if (state.profiles.isNotEmpty()) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = "已保存的主机",
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = 4.dp)
                    )

                    Surface(
                        shape = RoundedCornerShape(14.dp),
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
                                        .padding(horizontal = 14.dp, vertical = 14.dp),
                                    verticalAlignment = Alignment.Top
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .padding(top = 6.dp)
                                            .size(9.dp)
                                            .clip(CircleShape)
                                            .background(if (isActive) positiveGreen else colors.outline)
                                    )
                                    Spacer(Modifier.width(12.dp))
                                    Column(
                                        modifier = Modifier.weight(1f),
                                        verticalArrangement = Arrangement.spacedBy(4.dp)
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                                        ) {
                                            Text(
                                                text = profile.name,
                                                fontSize = 15.sp,
                                                fontWeight = FontWeight.Medium,
                                                color = colors.onSurface,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                            if (isActive) {
                                                Box(
                                                    modifier = Modifier
                                                        .clip(RoundedCornerShape(6.dp))
                                                        .background(colors.secondary.copy(alpha = 0.14f))
                                                        .padding(horizontal = 7.dp, vertical = 2.dp)
                                                ) {
                                                    Text(
                                                        text = "当前",
                                                        fontSize = 11.sp,
                                                        fontWeight = FontWeight.Medium,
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
                                        val user = profile.loggedInUsername?.trim().orEmpty()
                                        if (user.isNotEmpty()) {
                                            Surface(
                                                shape = RoundedCornerShape(6.dp),
                                                color = colors.surfaceVariant,
                                                border = BorderStroke(1.dp, colors.outline),
                                                modifier = Modifier.padding(top = 2.dp)
                                            ) {
                                                Row(
                                                    verticalAlignment = Alignment.CenterVertically,
                                                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp)
                                                ) {
                                                    Icon(
                                                        imageVector = Icons.Outlined.PersonOutline,
                                                        contentDescription = null,
                                                        tint = colors.onSurfaceVariant,
                                                        modifier = Modifier.size(13.dp)
                                                    )
                                                    Text(
                                                        text = "已登录 · $user",
                                                        fontSize = 11.sp,
                                                        fontWeight = FontWeight.Medium,
                                                        color = colors.onSurfaceVariant
                                                    )
                                                }
                                            }
                                        } else {
                                            Text(
                                                text = "未登录",
                                                fontSize = 11.sp,
                                                color = colors.onSurfaceVariant.copy(alpha = 0.7f)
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
                                    HorizontalDivider(color = colors.outline)
                                }
                            }
                        }
                    }
                }
            }

            // 4. Utilities when invoked from active workbench
            if (isModal && state.activeProfile != null) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = "工作台维护",
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = 4.dp)
                    )
                    Surface(
                        shape = RoundedCornerShape(14.dp),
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
                                        showToast("已清理静态资源缓存（保留登录态）", isError = false)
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
