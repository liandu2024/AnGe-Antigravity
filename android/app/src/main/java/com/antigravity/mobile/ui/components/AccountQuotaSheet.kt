package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import android.widget.Toast
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.FileDownload
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material.icons.outlined.SyncAlt
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.layer.drawLayer
import androidx.compose.ui.graphics.rememberGraphicsLayer
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.PlatformTextStyle
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.AutoSwitchConfig
import com.antigravity.mobile.data.model.AutoSwitchResponse
import com.antigravity.mobile.data.model.CockpitAccountQuota
import com.antigravity.mobile.data.model.QuotaBucketKind
import com.antigravity.mobile.data.model.CockpitQuotaBucket
import com.antigravity.mobile.data.model.CockpitQuotaResponse
import com.antigravity.mobile.data.model.DailyTokenRecord
import com.antigravity.mobile.data.model.TokenHistoryResponse
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.withTabularNums
import com.antigravity.mobile.ui.theme.OnyxType
import androidx.compose.ui.unit.em
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.ShareImageUtils
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.text.SimpleDateFormat
import java.util.*
import kotlin.math.roundToInt
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun AccountQuotaSheet(
    quotaData: CockpitQuotaResponse?,
    isRefreshing: Boolean,
    showWeeklyPaceCursor: Boolean = true,
    selectedQuotaBucket: QuotaBucketKind = QuotaBucketKind.GEMINI_5H,
    onSelectQuotaBucket: ((QuotaBucketKind) -> Unit)? = null,
    isMasked: Boolean = false,
    onToggleMask: () -> Unit = {},
    tokenHistory: TokenHistoryResponse? = null,
    isLoadingTokenHistory: Boolean = false,
    onLoadTokenHistory: (Boolean) -> Unit = {},
    onLazyRefresh: () -> Unit = {},
    onRefresh: () -> Unit,
    onSwitchAccount: (String) -> Unit,
    onDismiss: () -> Unit,
    initialTab: Int = 0,
    modifier: Modifier = Modifier
) {
    var selectedTab by remember(initialTab) { mutableIntStateOf(initialTab) }
    var isSavingTokenHistory by remember { mutableStateOf(false) }
    var isSharingTokenHistory by remember { mutableStateOf(false) }
    var showTokenHistoryShareSheet by remember { mutableStateOf(false) }
    var selectedHeatmapDate by remember { mutableStateOf<String?>(null) }
    var pendingSwitchAccount by remember { mutableStateOf<CockpitAccountQuota?>(null) }
    var paceDetailTitleAndInfo by remember { mutableStateOf<Triple<String, com.antigravity.mobile.data.model.WeeklyPaceInfo, CockpitQuotaBucket?>?>(null) }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val lifecycleOwner = androidx.lifecycle.compose.LocalLifecycleOwner.current
    val currentSelectedTab by rememberUpdatedState(selectedTab)
    val currentOnLoadTokenHistory by rememberUpdatedState(onLoadTokenHistory)
    val currentOnLazyRefresh by rememberUpdatedState(onLazyRefresh)
    val prefs = remember(context) { com.antigravity.mobile.data.service.PreferencesManager(context) }
    val currentLangPref by L10n.currentLangFlow.collectAsState()
    val currentLang = remember(currentLangPref) { L10n.currentLang }

    LaunchedEffect(selectedTab) {
        if (selectedTab == 0) {
            currentOnLazyRefresh()
            return@LaunchedEffect
        }
        if (selectedTab != 1) return@LaunchedEffect
        currentOnLoadTokenHistory(false)
        while (true) {
            kotlinx.coroutines.delay(60_000L)
            if (lifecycleOwner.lifecycle.currentState.isAtLeast(androidx.lifecycle.Lifecycle.State.RESUMED)) {
                currentOnLoadTokenHistory(false)
            }
        }
    }

    DisposableEffect(lifecycleOwner) {
        val observer = androidx.lifecycle.LifecycleEventObserver { _, event ->
            if (event == androidx.lifecycle.Lifecycle.Event.ON_RESUME && currentSelectedTab == 1) {
                currentOnLoadTokenHistory(false)
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
        }
    }
    var hasInitializedChartType by remember { mutableStateOf(tokenHistory != null) }
    var selectedChartType by remember {
        mutableStateOf(
            if (tokenHistory != null) {
                TokenHistoryChartType.resolveDefault(prefs.tokenHistoryChartType, tokenHistory.summary.activeDays)
            } else {
                TokenHistoryChartType.fromStorageKey(prefs.tokenHistoryChartType) ?: TokenHistoryChartType.DAILY_BARS
            }
        )
    }
    LaunchedEffect(tokenHistory) {
        if (!hasInitializedChartType && tokenHistory != null) {
            selectedChartType = TokenHistoryChartType.resolveDefault(
                prefs.tokenHistoryChartType,
                tokenHistory.summary.activeDays
            )
            hasInitializedChartType = true
        }
    }
    val isSystemDark = androidx.compose.foundation.isSystemInDarkTheme()
    val density = LocalDensity.current
    val cardGraphicsLayer = rememberGraphicsLayer()
    val scaledCardLayer = rememberGraphicsLayer()

    val current = quotaData?.currentAccount
    val otherAccounts = remember(quotaData, current) {
        val all = quotaData?.accounts ?: emptyList()
        if (current != null) {
            all.filter { it.id != current.id }
        } else {
            all
        }
    }
    val selectedRecord = remember(tokenHistory?.dailyMatrix, selectedHeatmapDate) {
        val matrix = tokenHistory?.dailyMatrix ?: emptyList()
        val activeDate = selectedHeatmapDate
            ?: matrix.lastOrNull { it.total > 0 }?.date
            ?: matrix.lastOrNull()?.date
        matrix.firstOrNull { it.date == activeDate }
    }
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val tightTextStyle = TextStyle(platformStyle = PlatformTextStyle(includeFontPadding = false))

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        sheetMaxWidth = Dp.Unspecified,
        containerColor = Color.Transparent,
        shape = RectangleShape,
        tonalElevation = 0.dp,
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) },
        modifier = modifier
            .fillMaxWidth()
            .fillMaxHeight()
    ) {
        TallSheetBody(containerColor = colors.background, onDismiss = onDismiss) {
        Column(
            modifier = Modifier.fillMaxSize()
        ) {
            SheetGrabHandle(color = colors.textMuted.copy(alpha = 0.30f))

            suspend fun captureTokenHistoryBitmap(): android.graphics.Bitmap {
                if (cardGraphicsLayer.size.width <= 0 || cardGraphicsLayer.size.height <= 0) {
                    kotlinx.coroutines.delay(120)
                }
                val size = cardGraphicsLayer.size
                val maxPixelHeight = 8192
                return if (size.height > maxPixelHeight) {
                    val ratio = maxPixelHeight.toFloat() / size.height
                    val target = androidx.compose.ui.unit.IntSize(
                        (size.width * ratio).roundToInt().coerceAtLeast(1),
                        maxPixelHeight
                    )
                    scaledCardLayer.record(density, androidx.compose.ui.unit.LayoutDirection.Ltr, target) {
                        scale(ratio, pivot = Offset.Zero) {
                            drawLayer(cardGraphicsLayer)
                        }
                    }
                    scaledCardLayer.toImageBitmap().asAndroidBitmap()
                } else {
                    cardGraphicsLayer.toImageBitmap().asAndroidBitmap()
                }
            }

            // Onyx v2 Sheet Header: 左侧隐私脱敏/保存，标题「账户与用量」，右侧刷新/分享 + 「完成」微描边胶囊
            OnyxSheetHeader(
                title = "账户与用量".loc,
                leadingAction = {
                    if (selectedTab == 0) {
                        OnyxOutlineIconButton(
                            icon = if (isMasked) Icons.Default.VisibilityOff else Icons.Default.Visibility,
                            contentDescription = "切换隐私遮罩".loc,
                            active = isMasked,
                            onClick = onToggleMask
                        )
                    } else {
                        OnyxOutlineIconButton(
                            icon = Icons.Default.FileDownload,
                            contentDescription = "保存到相册".loc,
                            enabled = tokenHistory != null && !isLoadingTokenHistory && !isSavingTokenHistory && !isSharingTokenHistory,
                            isLoading = isSavingTokenHistory,
                            onClick = {
                                if (tokenHistory == null || isSavingTokenHistory || isSharingTokenHistory) return@OnyxOutlineIconButton
                                scope.launch {
                                    isSavingTokenHistory = true
                                    try {
                                        ShareImageUtils.saveBitmapToGallery(context, captureTokenHistoryBitmap())
                                    } catch (e: CancellationException) {
                                        throw e
                                    } catch (e: Throwable) {
                                        android.util.Log.e("AccountQuotaSheet", "Save token history failed", e)
                                        Toast.makeText(context, "长图保存失败: %s".loc(e.localizedMessage ?: e.message.orEmpty()), Toast.LENGTH_SHORT).show()
                                    } finally {
                                        isSavingTokenHistory = false
                                    }
                                }
                            }
                        )
                    }
                },
                trailingActions = {
                    if (selectedTab == 0) {
                        OnyxOutlineIconButton(
                            icon = Icons.Default.Refresh,
                            contentDescription = "刷新".loc,
                            enabled = !isRefreshing,
                            isLoading = isRefreshing,
                            onClick = onRefresh
                        )
                    } else {
                        OnyxOutlineIconButton(
                            icon = Icons.Default.Share,
                            contentDescription = "分享".loc,
                            enabled = tokenHistory != null && !isLoadingTokenHistory && !isSavingTokenHistory && !isSharingTokenHistory,
                            isLoading = isLoadingTokenHistory || isSharingTokenHistory,
                            onClick = {
                                if (tokenHistory == null || isSavingTokenHistory || isSharingTokenHistory) return@OnyxOutlineIconButton
                                showTokenHistoryShareSheet = true
                            }
                        )
                    }
                },
                onDone = onDismiss
            )

            // Segmented tabs: 实时配额 | Token 历史看板
            OnyxSegmentedControl(
                labels = listOf("实时配额".loc, "Token 历史看板".loc),
                selectedIndex = selectedTab,
                onSelect = { selectedTab = it },
                modifier = Modifier
                    .padding(horizontal = 16.dp)
                    .padding(bottom = 12.dp)
            )

            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f, fill = false)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 16.dp, vertical = 4.dp)
                    .navigationBarsPadding(),
                verticalArrangement = Arrangement.spacedBy(16.dp)
            ) {
                if (selectedTab == 1) {
                    TokenHistoryTabContent(
                        tokenHistory = tokenHistory,
                        isLoading = isLoadingTokenHistory,
                        onRetry = { onLoadTokenHistory(true) },
                        selectedDate = selectedHeatmapDate,
                        onSelectDate = { selectedHeatmapDate = it },
                        selectedChart = selectedChartType,
                        onSelectChart = { chart ->
                            selectedChartType = chart
                            hasInitializedChartType = true
                            prefs.tokenHistoryChartType = chart.storageKey
                        }
                    )
                } else {
                // Section 1: 当前使用账号（单层纯白细框卡片，去掉双层蓝框与杂乱标题条）
                if (current != null) {
                    AccountQuotaCard(
                        account = current,
                        isCurrent = true,
                        isMasked = isMasked,
                        showWeeklyPaceCursor = showWeeklyPaceCursor,
                        selectedQuotaBucket = selectedQuotaBucket,
                        onSelectQuotaBucket = onSelectQuotaBucket,
                        onWeeklyClick = { title, info, b -> paceDetailTitleAndInfo = Triple(title, info, b) },
                        onSwitch = null,
                        currentLang = currentLang
                    )
                }

                // Section 2: 精简折叠式「多账号联动 & Cockpit Tools」卡片
                if (quotaData?.needsCockpitInstall == true) {
                    val clipboard = androidx.compose.ui.platform.LocalClipboardManager.current
                    val context = LocalContext.current
                    var isGuideExpanded by remember { mutableStateOf(false) }

                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        OnyxSectionHeader(
                            title = "多账号联动".loc,
                            trailing = {
                                OnyxMonochromeBadge(text = "可选".loc)
                            }
                        )
                        OnyxGroupedCard {
                            OnyxDisclosureRow(
                                title = "未检测到 Cockpit Tools".loc,
                                subtitle = "单账号模式已正常工作；接入后支持一键切号".loc,
                                leadingIcon = Icons.Outlined.Link,
                                expanded = isGuideExpanded,
                                onToggle = { isGuideExpanded = !isGuideExpanded }
                            ) {
                                Column(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 14.dp, vertical = 12.dp),
                                    verticalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Text(
                                        text = "1. 下载安装：从 GitHub Releases 下载 Cockpit Tools 桌面端，在应用中添加/登录备用账号；".loc,
                                        color = colors.textSecondary,
                                        fontSize = 12.sp,
                                        lineHeight = 17.sp
                                    )
                                    Text(
                                        text = "2. 网关联动：在网关电脑终端运行 mgy cockpit，按回车一键开启 HTTP 报表服务与 Token 并重启；".loc,
                                        color = colors.textSecondary,
                                        fontSize = 12.sp,
                                        lineHeight = 17.sp
                                    )
                                    Text(
                                        text = "3. 手机刷新：在手机端下拉刷新，即可查看到所有备用账号的实时额度并自由切换。".loc,
                                        color = colors.textSecondary,
                                        fontSize = 12.sp,
                                        lineHeight = 17.sp
                                    )
                                }
                            }

                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 14.dp)
                                    .padding(bottom = 14.dp, top = 2.dp),
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                OnyxOutlineActionButton(
                                    label = "复制 GitHub 链接".loc,
                                    icon = Icons.Outlined.ContentCopy,
                                    compact = true,
                                    onClick = {
                                        clipboard.setText(androidx.compose.ui.text.AnnotatedString("https://github.com/jlcodes99/cockpit-tools"))
                                        Toast.makeText(context, "GitHub 链接已复制".loc, Toast.LENGTH_SHORT).show()
                                    },
                                    modifier = Modifier.weight(1f)
                                )
                                OnyxOutlineActionButton(
                                    label = "复制安装命令".loc,
                                    icon = Icons.Outlined.ContentCopy,
                                    compact = true,
                                    onClick = {
                                        clipboard.setText(androidx.compose.ui.text.AnnotatedString("mgy cockpit"))
                                        Toast.makeText(context, "命令已复制: mgy cockpit".loc, Toast.LENGTH_SHORT).show()
                                    },
                                    modifier = Modifier.weight(1f)
                                )
                            }
                        }
                    }
                } else if (otherAccounts.isNotEmpty()) {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        OnyxSectionHeader(title = "备用账号 (%d)".loc(otherAccounts.size))

                        otherAccounts.forEach { acc ->
                            AccountQuotaCard(
                                account = acc,
                                isCurrent = false,
                                isMasked = isMasked,
                                showWeeklyPaceCursor = showWeeklyPaceCursor,
                                onWeeklyClick = { title, info, b -> paceDetailTitleAndInfo = Triple(title, info, b) },
                                onSwitch = { pendingSwitchAccount = acc },
                                currentLang = currentLang
                            )
                        }

                        AutoSwitchCollapsibleCard(currentLang = currentLang)
                    }
                }

                // Footer: Updated at time
                quotaData?.updatedAt?.takeIf { it > 0 }?.let { timestamp ->
                    val date = Date(timestamp)
                    val timeFmt = SimpleDateFormat("HH:mm:ss", Locale.getDefault())
                    Text(
                        text = "配额数据同步于 %s".loc(timeFmt.format(date)),
                        color = colors.textMuted,
                        fontSize = 11.sp,
                        lineHeight = 14.sp,
                        style = tightTextStyle.withTabularNums(),
                        modifier = Modifier
                            .fillMaxWidth()
                            .wrapContentWidth(Alignment.CenterHorizontally)
                            .padding(top = 2.dp, bottom = 20.dp)
                    )
                }
                }
            }

            // 离屏高清长图海报录制容器（0 尺寸占位，屏幕外布局，完整测量并绘制到 GraphicsLayer）
            if (tokenHistory != null) {
                Box(
                    modifier = Modifier
                        .layout { measurable, _ ->
                            val widthPx = (TOKEN_HISTORY_SHARE_CARD_WIDTH.toPx()).roundToInt()
                            val placeable = measurable.measure(
                                Constraints(
                                    minWidth = widthPx,
                                    maxWidth = widthPx,
                                    minHeight = 0,
                                    maxHeight = Constraints.Infinity
                                )
                            )
                            layout(0, 0) {
                                placeable.place(-10000, -10000)
                            }
                        }
                        .drawWithContent {
                            cardGraphicsLayer.record {
                                this@drawWithContent.drawContent()
                            }
                        }
                ) {
                    TokenHistoryShareCard(
                        tokenHistory = tokenHistory,
                        selectedRecord = selectedRecord,
                        chartType = selectedChartType,
                        skin = prefs.resolvedShareCardSkin(isSystemDark)
                    )
                }
            }
        }
            }
    }

    // Switch account confirmation dialog
    pendingSwitchAccount?.let { acc ->
        AlertDialog(
            onDismissRequest = { pendingSwitchAccount = null },
            title = {
                Text(
                    text = "确认切换账号".loc,
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold
                )
            },
            text = {
                Text(
                    text = "切换到 %s 将关闭并重启电脑上的 Antigravity。".loc(if (isMasked) maskEmail(acc.email) else acc.email),
                    color = colors.textSecondary,
                    fontSize = 14.sp
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        val targetId = acc.id
                        pendingSwitchAccount = null
                        onSwitchAccount(targetId)
                    },
                    colors = onyxPrimaryButtonColors(),
                    shape = onyxRadius.fieldShape
                ) {
                    Text("切换并重启 Antigravity".loc, fontWeight = FontWeight.SemiBold)
                }
            },
            dismissButton = {
                TextButton(onClick = { pendingSwitchAccount = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            },
            shape = onyxRadius.panelShape,
            containerColor = colors.surface,
            tonalElevation = 0.dp
        )
    }

    paceDetailTitleAndInfo?.let { (title, info, bucket) ->
        WeeklyPaceDetailDialog(
            title = title,
            info = info,
            bucket = bucket,
            currentLang = currentLang,
            onDismiss = { paceDetailTitleAndInfo = null }
        )
    }

    if (showTokenHistoryShareSheet && tokenHistory != null) {
        TokenHistoryShareCardSheet(
            tokenHistory = tokenHistory,
            selectedRecord = selectedRecord,
            chartType = selectedChartType,
            onDismiss = { showTokenHistoryShareSheet = false }
        )
    }
}

private val CompactPlatformTextStyle = PlatformTextStyle(includeFontPadding = false)
private val CompactTextStyle = TextStyle(platformStyle = CompactPlatformTextStyle)

@Composable
private fun AccountQuotaCard(
    account: CockpitAccountQuota,
    isCurrent: Boolean,
    isMasked: Boolean,
    showWeeklyPaceCursor: Boolean = true,
    selectedQuotaBucket: QuotaBucketKind = QuotaBucketKind.GEMINI_5H,
    onSelectQuotaBucket: ((QuotaBucketKind) -> Unit)? = null,
    onWeeklyClick: ((String, com.antigravity.mobile.data.model.WeeklyPaceInfo, CockpitQuotaBucket?) -> Unit)? = null,
    onSwitch: (() -> Unit)?,
    currentLang: L10n.AppLang = L10n.currentLang
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    var showBucketMenu by remember { mutableStateOf(false) }

    OnyxGroupedCard(
        contentPadding = PaddingValues(14.dp)
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            // Header row: Email + 黑白反色 TierBadge + 使用中绿点 | 右侧 自动最紧下拉 / 切换按钮
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Column(
                    modifier = Modifier.weight(1f).padding(end = 10.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        val displayEmail = if (isMasked) maskEmail(account.email) else account.email
                        Text(
                            text = displayEmail,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            lineHeight = 20.sp,
                            fontWeight = FontWeight.SemiBold,
                            style = CompactTextStyle,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        TierBadge(tier = account.subscriptionTier)
                    }
                    if (isCurrent) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(6.dp)
                                    .clip(CircleShape)
                                    .background(colors.accentGreen)
                            )
                            Text(
                                text = "使用中".loc,
                                color = colors.accentGreen,
                                fontSize = 12.sp,
                                lineHeight = 16.sp,
                                fontWeight = FontWeight.Medium,
                                style = CompactTextStyle
                            )
                        }
                    }
                }

                if (isCurrent && onSelectQuotaBucket != null) {
                    val bucketOptions = remember(account.isFreeTier, currentLang) {
                        val autoLabel = when (currentLang) {
                            L10n.AppLang.EN -> "Auto Tightest"
                            L10n.AppLang.JA -> "自動最小"
                            L10n.AppLang.ZH_HANT -> "自動最緊"
                            L10n.AppLang.ZH -> "自动最紧"
                        }
                        if (account.isFreeTier) {
                            listOf(
                                QuotaBucketKind.AUTO to autoLabel,
                                QuotaBucketKind.GEMINI_WEEKLY to "Gemini · Weekly",
                                QuotaBucketKind.CLAUDE_WEEKLY to "Claude · Weekly"
                            )
                        } else {
                            listOf(
                                QuotaBucketKind.AUTO to autoLabel,
                                QuotaBucketKind.GEMINI_5H to "Gemini · 5h",
                                QuotaBucketKind.GEMINI_WEEKLY to "Gemini · Weekly",
                                QuotaBucketKind.CLAUDE_5H to "Claude · 5h",
                                QuotaBucketKind.CLAUDE_WEEKLY to "Claude · Weekly"
                            )
                        }
                    }
                    val activeBucketLabel = bucketOptions.firstOrNull { it.first == selectedQuotaBucket }?.second
                        ?: bucketOptions.first().second
                    Box {
                        Surface(
                            onClick = { showBucketMenu = true },
                            shape = onyxRadius.fieldShape,
                            color = colors.surface,
                            border = androidx.compose.foundation.BorderStroke(0.8.dp, colors.border),
                            tonalElevation = 0.dp
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(3.dp)
                            ) {
                                Text(
                                    text = activeBucketLabel,
                                    color = colors.textPrimary,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    softWrap = false
                                )
                                Icon(
                                    imageVector = Icons.Default.KeyboardArrowDown,
                                    contentDescription = null,
                                    tint = colors.textMuted,
                                    modifier = Modifier.size(14.dp)
                                )
                            }
                        }
                        OnyxDropdownMenu(
                            expanded = showBucketMenu,
                            onDismissRequest = { showBucketMenu = false }
                        ) {
                            bucketOptions.forEach { (kind, label) ->
                                DropdownMenuItem(
                                    text = {
                                        Text(
                                            text = label,
                                            fontSize = 13.sp,
                                            fontWeight = if (selectedQuotaBucket == kind) FontWeight.SemiBold else FontWeight.Normal,
                                            color = colors.textPrimary
                                        )
                                    },
                                    onClick = {
                                        showBucketMenu = false
                                        onSelectQuotaBucket(kind)
                                    }
                                )
                            }
                        }
                    }
                } else if (!isCurrent && onSwitch != null) {
                    OnyxOutlineActionButton(
                        label = "切换".loc,
                        compact = true,
                        onClick = onSwitch
                    )
                }
            }

            OnyxHairlineDivider()

            val isFree = account.isFreeTier
            val resolvedSelectedKind = if (isCurrent) {
                account.resolvedQuotaDisplay(selectedQuotaBucket)?.first
            } else {
                null
            }

            // 2×2 对称细框配额格（选中态使用 1.5dp colors.textPrimary 高对比单色细框）
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                if (isFree) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        QuotaMetricCell(
                            title = "Gemini · Weekly",
                            bucket = account.geminiWeekly,
                            tier = account.subscriptionTier,
                            showPaceCursor = showWeeklyPaceCursor,
                            isCurrentAccount = isCurrent,
                            isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.GEMINI_WEEKLY,
                            onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.GEMINI_WEEKLY) } },
                            onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Gemini · Weekly", it, account.geminiWeekly) } },
                            modifier = Modifier.weight(1f)
                        )
                        QuotaMetricCell(
                            title = "Claude · Weekly",
                            bucket = account.claudeWeekly,
                            tier = account.subscriptionTier,
                            showPaceCursor = showWeeklyPaceCursor,
                            isCurrentAccount = isCurrent,
                            isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.CLAUDE_WEEKLY,
                            onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.CLAUDE_WEEKLY) } },
                            onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Claude · Weekly", it, account.claudeWeekly) } },
                            modifier = Modifier.weight(1f)
                        )
                    }
                } else {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        QuotaMetricCell(
                            title = "Gemini · 5h",
                            bucket = account.gemini5h,
                            tier = account.subscriptionTier,
                            showPaceCursor = showWeeklyPaceCursor,
                            isCurrentAccount = isCurrent,
                            isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.GEMINI_5H,
                            onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.GEMINI_5H) } },
                            onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Gemini · 5h", it, account.gemini5h) } },
                            modifier = Modifier.weight(1f)
                        )
                        QuotaMetricCell(
                            title = "Gemini · Weekly",
                            bucket = account.geminiWeekly,
                            tier = account.subscriptionTier,
                            showPaceCursor = showWeeklyPaceCursor,
                            isCurrentAccount = isCurrent,
                            isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.GEMINI_WEEKLY,
                            onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.GEMINI_WEEKLY) } },
                            onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Gemini · Weekly", it, account.geminiWeekly) } },
                            modifier = Modifier.weight(1f)
                        )
                    }

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        QuotaMetricCell(
                            title = "Claude · 5h",
                            bucket = account.claude5h,
                            tier = account.subscriptionTier,
                            showPaceCursor = showWeeklyPaceCursor,
                            isCurrentAccount = isCurrent,
                            isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.CLAUDE_5H,
                            onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.CLAUDE_5H) } },
                            onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Claude · 5h", it, account.claude5h) } },
                            modifier = Modifier.weight(1f)
                        )
                        QuotaMetricCell(
                            title = "Claude · Weekly",
                            bucket = account.claudeWeekly,
                            tier = account.subscriptionTier,
                            showPaceCursor = showWeeklyPaceCursor,
                            isCurrentAccount = isCurrent,
                            isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.CLAUDE_WEEKLY,
                            onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.CLAUDE_WEEKLY) } },
                            onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Claude · Weekly", it, account.claudeWeekly) } },
                            modifier = Modifier.weight(1f)
                        )
                    }
                }
            }

            val activeResets = account.activeBankedResets
            if (activeResets.isNotEmpty()) {
                OnyxHairlineDivider()
                BankedResetsReadOnlySection(resets = activeResets)
            }
        }
    }
}

@Composable
private fun BankedResetsReadOnlySection(
    resets: List<com.antigravity.mobile.data.model.BankedQuotaReset>
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val isDark = colors.isDark
    val tealAccent = if (isDark) Color(0xFF14B8A6) else Color(0xFF0D9488)
    val amberWarn = if (isDark) Color(0xFFF59E0B) else Color(0xFFD97706)
    val inactiveBadgeBg = colors.textSecondary.copy(alpha = if (isDark) 0.18f else 0.13f)
    val inactiveBadgeText = colors.textPrimary.copy(alpha = if (isDark) 0.76f else 0.68f)

    Column(
        modifier = Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        resets.forEach { card ->
            val isClaimable = card.effectiveClaimable
            val scopeText = card.formattedBuckets
            val expireText = card.formattedExpireMmDd?.let { mmdd ->
                "%s 过期".loc(mmdd)
            }
            val statusText = when {
                card.isExpired -> "已过期".loc
                isClaimable -> "可核销".loc
                card.isUsageBelowThreshold -> "未达阈值".loc
                else -> "暂不可用".loc
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(onyxRadius.fieldShape)
                    .background(colors.surfaceVariant.copy(alpha = if (isDark) 0.85f else 0.55f))
                    .border(
                        width = if (isClaimable) 0.8.dp else 0.5.dp,
                        color = if (isClaimable) tealAccent.copy(alpha = 0.35f) else colors.border,
                        shape = onyxRadius.fieldShape
                    )
                    .padding(horizontal = 10.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Refresh,
                    contentDescription = null,
                    tint = if (isClaimable) tealAccent else colors.textSecondary,
                    modifier = Modifier.size(15.dp)
                )

                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        Text(
                            text = card.resolvedTitle,
                            color = colors.textPrimary,
                            fontSize = 13.sp,
                            lineHeight = 15.sp,
                            fontWeight = FontWeight.SemiBold,
                            style = CompactTextStyle,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        Box(
                            modifier = Modifier
                                .clip(onyxRadius.microShape)
                                .background(
                                    if (isClaimable) tealAccent.copy(alpha = 0.14f)
                                    else inactiveBadgeBg
                                )
                                .padding(horizontal = 5.dp, vertical = 1.dp)
                        ) {
                            Text(
                                text = "×${card.remainingCount}",
                                color = if (isClaimable) tealAccent else inactiveBadgeText,
                                fontSize = 11.sp,
                                lineHeight = 14.sp,
                                fontWeight = FontWeight.Bold,
                                style = CompactTextStyle.withTabularNums(),
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }

                    if (scopeText != null || expireText != null) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            if (scopeText != null) {
                                Text(
                                    text = scopeText,
                                    color = colors.textSecondary,
                                    fontSize = 11.sp,
                                    lineHeight = 13.sp,
                                    style = CompactTextStyle,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                            }
                            if (scopeText != null && expireText != null) {
                                Text(
                                    text = "·",
                                    color = colors.textMuted,
                                    fontSize = 11.sp,
                                    lineHeight = 13.sp,
                                    style = CompactTextStyle
                                )
                            }
                            if (expireText != null) {
                                Text(
                                    text = expireText,
                                    color = if (card.isExpiringSoon) amberWarn else colors.textSecondary,
                                    fontSize = 11.sp,
                                    lineHeight = 13.sp,
                                    fontWeight = if (card.isExpiringSoon) FontWeight.SemiBold else FontWeight.Normal,
                                    style = CompactTextStyle,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }
                    }
                }

                Box(
                    modifier = Modifier
                        .clip(onyxRadius.microShape)
                        .background(
                            if (isClaimable) tealAccent.copy(alpha = 0.14f)
                            else inactiveBadgeBg
                        )
                        .padding(horizontal = 8.dp, vertical = 3.dp)
                ) {
                    Text(
                        text = statusText,
                        color = if (isClaimable) tealAccent else inactiveBadgeText,
                        fontSize = 11.sp,
                        lineHeight = 14.sp,
                        fontWeight = FontWeight.SemiBold,
                        style = CompactTextStyle,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
        }
    }
}

@Composable
private fun TierBadge(tier: String?) {
    val norm = tier?.trim()?.uppercase(Locale.US) ?: return
    when (norm) {
        "ULTRA", "PRO" -> {
            Spacer(modifier = Modifier.width(7.dp))
            OnyxMonochromeBadge(
                text = norm,
                inverted = true
            )
        }
        "FREE" -> {
            Spacer(modifier = Modifier.width(7.dp))
            OnyxMonochromeBadge(
                text = "FREE",
                inverted = false
            )
        }
    }
}

@Composable
private fun QuotaMetricCell(
    title: String,
    bucket: CockpitQuotaBucket?,
    isArgon: Boolean = false,
    isCarbon: Boolean = false,
    tier: String? = null,
    showPaceCursor: Boolean = true,
    isCurrentAccount: Boolean = false,
    isSelected: Boolean = false,
    onSelect: (() -> Unit)? = null,
    onWeeklyClick: ((com.antigravity.mobile.data.model.WeeklyPaceInfo) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val percent = bucket?.remainingPercent?.coerceIn(0.0, 100.0) ?: 0.0
    val isPaceSupported = title.contains("Weekly", ignoreCase = true) ||
        title.contains("5h", ignoreCase = true) ||
        isArgon ||
        isCarbon ||
        title.contains("Argon", ignoreCase = true) ||
        title.contains("Carbon", ignoreCase = true)
    val paceInfo = remember(bucket, title, tier) {
        if (isPaceSupported) bucket?.calculatePaceForTitle(title, tier) else null
    }
    val barColor = when {
        percent >= 50.0 -> colors.accentGreen
        percent > 20.0 -> colors.accentOrange
        else -> colors.accentRed
    }
    val cellShape = onyxRadius.fieldShape
    var baseModifier = modifier
        .clip(cellShape)
        .background(colors.surface)
        .border(
            width = if (isSelected) 1.5.dp else 0.7.dp,
            color = if (isSelected) colors.textPrimary else colors.border,
            shape = cellShape
        )
        .padding(horizontal = 11.dp, vertical = 11.dp)

    if (isCurrentAccount && !isSelected && onSelect != null) {
        baseModifier = baseModifier.clickable { onSelect() }
    } else if (isPaceSupported && paceInfo != null && onWeeklyClick != null) {
        baseModifier = baseModifier.clickable { onWeeklyClick(paceInfo) }
    }

    Column(
        modifier = baseModifier,
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.Top,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Text(
                text = title,
                color = colors.textSecondary,
                fontSize = 12.sp,
                lineHeight = 16.sp,
                fontWeight = FontWeight.Medium,
                style = CompactTextStyle,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f).padding(end = 6.dp)
            )
            val pctText = if (percent == 100.0 || percent == 0.0) {
                "${percent.roundToInt()}%"
            } else {
                String.format(Locale.US, "%.1f%%", percent)
            }
            Text(
                text = pctText,
                color = if (percent <= 20.0) colors.accentRed else colors.textPrimary,
                fontSize = 14.sp,
                lineHeight = 18.sp,
                fontWeight = FontWeight.Bold,
                style = CompactTextStyle.withTabularNums(),
                maxLines = 1,
                softWrap = false
            )
        }

        // Progress bar with optional quota pace cursor
        val hasCursor = isPaceSupported && showPaceCursor && paceInfo != null
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(if (hasCursor) 8.dp else 5.dp),
            contentAlignment = Alignment.CenterStart
        ) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(5.dp)
                    .clip(CircleShape)
                    .background(colors.tertiaryBackground)
            ) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth(fraction = (percent / 100.0).toFloat().coerceIn(0f, 1f))
                        .fillMaxHeight()
                        .clip(CircleShape)
                        .background(barColor)
                )
            }

            if (hasCursor) {
                val expectedFrac = (paceInfo.expectedRemainingPercent / 100.0).toFloat().coerceIn(0f, 1f)
                val needleColor = if (paceInfo.isOverPacing) {
                    colors.accentOrange
                } else {
                    colors.textMuted
                }
                BoxWithConstraints(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(8.dp),
                    contentAlignment = Alignment.CenterStart
                ) {
                    val maxW = maxWidth
                    val needleOffset = (maxW * expectedFrac - 0.75.dp).coerceIn(0.dp, (maxW - 1.5.dp).coerceAtLeast(0.dp))
                    Box(
                        modifier = Modifier
                            .padding(start = needleOffset)
                            .size(width = 1.5.dp, height = 8.dp)
                            .clip(CircleShape)
                            .background(needleColor)
                    )
                }
            }
        }

        val displayText = bucket?.resetCountdownDisplay?.takeIf { it.isNotBlank() } ?: "已就绪".loc
        Text(
            text = displayText,
            color = colors.textMuted,
            fontSize = 11.sp,
            lineHeight = 14.sp,
            style = CompactTextStyle.withTabularNums(),
            maxLines = 2,
            overflow = TextOverflow.Ellipsis
        )
    }
}

@Composable
private fun WeeklyPaceDetailDialog(
    title: String,
    info: com.antigravity.mobile.data.model.WeeklyPaceInfo,
    bucket: CockpitQuotaBucket? = null,
    currentLang: L10n.AppLang,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    AlertDialog(
        onDismissRequest = onDismiss,
        title = {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(10.dp)
                        .clip(CircleShape)
                        .background(if (info.isOverPacing) Color(0xFFFF9F0A) else colors.accentGreen)
                )
                Text(
                    text = "$title 消耗节奏分析".loc,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.Bold,
                    color = colors.textPrimary
                )
            }
        },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                // 状态卡片
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.fieldShape)
                        .background(
                            if (info.isOverPacing) Color(0xFFFF9F0A).copy(alpha = 0.12f)
                            else colors.accentGreen.copy(alpha = 0.12f)
                        )
                        .border(
                            1.dp,
                            if (info.isOverPacing) Color(0xFFFF9F0A).copy(alpha = 0.35f)
                            else colors.accentGreen.copy(alpha = 0.35f),
                            onyxRadius.fieldShape
                        )
                        .padding(12.dp)
                ) {
                    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Icon(
                                imageVector = if (info.isOverPacing) Icons.Default.Warning else Icons.Default.CheckCircle,
                                contentDescription = null,
                                tint = if (info.isOverPacing) colors.accentOrange else colors.accentGreen,
                                modifier = Modifier.size(16.dp)
                            )
                            Text(
                                text = if (info.isOverPacing) "消耗偏快 (超速透支)".loc else "节奏健康 (额度充裕)".loc,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.Bold,
                                color = if (info.isOverPacing) colors.accentOrange else colors.accentGreen
                            )
                        }
                        val usedPctText = String.format(Locale.US, "%.1f%%", info.usedPercent)
                        val expectedUsedPctText = String.format(Locale.US, "%.1f%%", info.expectedUsedPercent)
                        Text(
                            text = if (info.isOverPacing) {
                                "当前额度已消耗 %1\$s，快于 %2\$s时间匀速基准线 (%3\$s)。若保持此速率可能在周期结束前提前耗尽。".loc(
                                    usedPctText,
                                    info.windowLabel,
                                    expectedUsedPctText
                                )
                            } else {
                                "当前额度已消耗 %1\$s，低于或符合 %2\$s时间匀速基准线 (%3\$s)。剩余额度充足，无需担心断粮。".loc(
                                    usedPctText,
                                    info.windowLabel,
                                    expectedUsedPctText
                                )
                            },
                            fontSize = 12.sp,
                            lineHeight = 16.sp,
                            color = colors.textSecondary
                        )
                    }
                }

                // 数值对比明细表
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.fieldShape)
                        .background(colors.surfaceVariant.copy(alpha = 0.6f))
                        .padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    PaceDetailRow("当前实际剩余".loc, String.format(Locale.US, "%.1f%%", info.actualRemainingPercent), colors.textPrimary)
                    PaceDetailRow("当前实际已用".loc, String.format(Locale.US, "%.1f%%", info.usedPercent), colors.textPrimary)
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.4f))
                    PaceDetailRow("%s匀速应剩 (游标位)".loc(info.windowLabel), String.format(Locale.US, "%.1f%%", info.expectedRemainingPercent), colors.textSecondary)
                    PaceDetailRow("%s匀速应耗基准".loc(info.windowLabel), String.format(Locale.US, "%.1f%%", info.expectedUsedPercent), colors.textSecondary)
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.4f))
                    PaceDetailRow(
                        label = "节奏差值 (实际 - 理论)".loc,
                        value = (if (info.paceDeltaPercent >= 0) "+" else "") + String.format(Locale.US, "%.1f%%", info.paceDeltaPercent),
                        color = if (info.isOverPacing) Color(0xFFFF9F0A) else colors.accentGreen
                    )
                    PaceDetailRow("重置倒计时".loc, info.resetCountdownDisplay, colors.textSecondary)
                    if (bucket != null && (bucket.estCycleUsedTokens > 0L || bucket.estReliable)) {
                        HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.4f))
                        if (bucket.estCycleUsedTokens > 0L) {
                            PaceDetailRow(
                                label = when (currentLang) {
                                    L10n.AppLang.EN -> "Observed Cycle Used"
                                    L10n.AppLang.JA -> "今周期の観測消費量"
                                    L10n.AppLang.ZH_HANT -> "本週期觀測已耗"
                                    L10n.AppLang.ZH -> "本周期观测已耗"
                                },
                                value = "~${formatTokensCompact(bucket.estCycleUsedTokens)}",
                                color = colors.textPrimary
                            )
                        }
                        if (bucket.estReliable && bucket.estRemainingTokens > 0L) {
                            PaceDetailRow(
                                label = when (currentLang) {
                                    L10n.AppLang.EN -> "Estimated Remaining"
                                    L10n.AppLang.JA -> "残り推定トークン"
                                    L10n.AppLang.ZH_HANT -> "本週期估算約剩"
                                    L10n.AppLang.ZH -> "本周期估算约剩"
                                },
                                value = "~${formatTokensCompact(bucket.estRemainingTokens)}",
                                color = colors.accentBlue
                            )
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) {
                Text("知道了".loc, fontWeight = FontWeight.SemiBold, color = colors.accentBlue)
            }
        },
        shape = onyxRadius.panelShape,
        containerColor = colors.surface,
        tonalElevation = 0.dp
    )
}

@Composable
private fun PaceDetailRow(label: String, value: String, color: Color) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = label,
            fontSize = 12.sp,
            color = AntigravityTheme.colors.textSecondary,
            modifier = Modifier.weight(1f).padding(end = 8.dp)
        )
        Text(
            text = value,
            fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold,
            color = color,
            maxLines = 1,
            softWrap = false
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun AutoSwitchCollapsibleCard(
    currentLang: L10n.AppLang
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val scope = rememberCoroutineScope()
    var expanded by remember { mutableStateOf(false) }
    var state by remember { mutableStateOf<AutoSwitchResponse?>(null) }
    var isSaving by remember { mutableStateOf(false) }
    var errorMsg by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(Unit) {
        ApiClient.defaultInstance?.fetchAutoSwitchConfig()?.onSuccess {
            state = it
        }
    }

    fun updatePatch(patch: kotlinx.serialization.json.JsonObject) {
        scope.launch {
            isSaving = true
            errorMsg = null
            val res = ApiClient.defaultInstance?.updateAutoSwitchConfig(patch)
            res?.onSuccess { state = it }?.onFailure { errorMsg = it.message }
            isSaving = false
        }
    }

    val cfg = state?.config ?: AutoSwitchConfig()
    val statusText = when (state?.status?.state) {
        "watching" -> when (currentLang) {
            L10n.AppLang.EN -> "Watching"
            L10n.AppLang.JA -> "監視中"
            L10n.AppLang.ZH_HANT -> "監控中"
            L10n.AppLang.ZH -> "监控中"
        }
        "pending_debounce" -> when (currentLang) {
            L10n.AppLang.EN -> "Pending"
            L10n.AppLang.JA -> "確認中"
            L10n.AppLang.ZH_HANT -> "防抖確認"
            L10n.AppLang.ZH -> "防抖确认"
        }
        "cooldown" -> when (currentLang) {
            L10n.AppLang.EN -> "Cooldown"
            L10n.AppLang.JA -> "クールダウン"
            L10n.AppLang.ZH_HANT -> "冷卻中"
            L10n.AppLang.ZH -> "冷却中"
        }
        "waiting_idle" -> when (currentLang) {
            L10n.AppLang.EN -> "Waiting Idle"
            L10n.AppLang.JA -> "待機中"
            L10n.AppLang.ZH_HANT -> "等待閒置"
            L10n.AppLang.ZH -> "等待空闲"
        }
        "no_candidates" -> when (currentLang) {
            L10n.AppLang.EN -> "No Backup"
            L10n.AppLang.JA -> "候補なし"
            L10n.AppLang.ZH_HANT -> "無可用備號"
            L10n.AppLang.ZH -> "无可用备号"
        }
        "switched" -> when (currentLang) {
            L10n.AppLang.EN -> "Switched"
            L10n.AppLang.JA -> "切替済"
            L10n.AppLang.ZH_HANT -> "已切換"
            L10n.AppLang.ZH -> "已切换"
        }
        "error" -> when (currentLang) {
            L10n.AppLang.EN -> "Error"
            L10n.AppLang.JA -> "エラー"
            L10n.AppLang.ZH_HANT -> "切換異常"
            L10n.AppLang.ZH -> "切换异常"
        }
        else -> when (currentLang) {
            L10n.AppLang.EN -> "Off"
            L10n.AppLang.JA -> "オフ"
            L10n.AppLang.ZH_HANT -> "已關閉"
            L10n.AppLang.ZH -> "已关闭"
        }
    }

    OnyxGroupedCard {
        OnyxDisclosureRow(
            title = when (currentLang) {
                L10n.AppLang.EN -> "Threshold Auto-Switch"
                L10n.AppLang.JA -> "しきい値自動アカウント切替"
                L10n.AppLang.ZH_HANT -> "閾值自動切換帳號"
                L10n.AppLang.ZH -> "阈值自动切号"
            },
            leadingIcon = Icons.Outlined.SyncAlt,
            titleBadge = {
                OnyxMonochromeBadge(
                    text = statusText,
                    accentColor = if (cfg.enabled) colors.accentGreen else null
                )
            },
            expanded = expanded,
            onToggle = { expanded = !expanded }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = when (currentLang) {
                            L10n.AppLang.EN -> "Enable Auto-Switch"
                            L10n.AppLang.JA -> "自動切替を有効にする"
                            L10n.AppLang.ZH_HANT -> "啟用閾值自動切換"
                            L10n.AppLang.ZH -> "启用阈值自动切换"
                        },
                        fontSize = 13.sp,
                        color = colors.textPrimary
                    )
                    Switch(
                        checked = cfg.enabled,
                        enabled = !isSaving,
                        onCheckedChange = { checked ->
                            updatePatch(buildJsonObject { put("enabled", checked) })
                        },
                        colors = onyxSwitchColors()
                    )
                }

                // Target bucket chips
                Text(
                    text = when (currentLang) {
                        L10n.AppLang.EN -> "Monitored Bucket"
                        L10n.AppLang.JA -> "監視バケット"
                        L10n.AppLang.ZH_HANT -> "監控額度維度"
                        L10n.AppLang.ZH -> "监控额度维度"
                    },
                    fontSize = 12.sp,
                    color = colors.textSecondary
                )
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    listOf(
                        "gemini_5h" to "Gemini · 5h",
                        "gemini_weekly" to "Gemini · Weekly",
                        "claude_5h" to "Claude · 5h",
                        "claude_weekly" to "Claude · Weekly"
                    ).forEach { (key, label) ->
                        val active = cfg.targetBucket == key
                        Box(
                            modifier = Modifier
                                .clip(onyxRadius.fieldShape)
                                .background(if (active) colors.accentIndigo else colors.surfaceVariant)
                                .border(0.7.dp, if (active) Color.Transparent else colors.border, onyxRadius.fieldShape)
                                .clickable(enabled = !isSaving) {
                                    updatePatch(buildJsonObject { put("target_bucket", key) })
                                }
                                .padding(horizontal = 9.dp, vertical = 5.dp)
                        ) {
                            Text(
                                text = label,
                                fontSize = 11.sp,
                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (active) colors.onAccent else colors.textSecondary
                            )
                        }
                    }
                }

                // Threshold chips
                Text(
                    text = when (currentLang) {
                        L10n.AppLang.EN -> "Switch Below Remaining (%)"
                        L10n.AppLang.JA -> "残量しきい値 (%)"
                        L10n.AppLang.ZH_HANT -> "剩餘低於閾值時切換"
                        L10n.AppLang.ZH -> "剩余低于阈值时切换"
                    },
                    fontSize = 12.sp,
                    color = colors.textSecondary
                )
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    listOf(5, 10, 15, 20, 30).forEach { pct ->
                        val active = cfg.thresholdPercent.roundToInt() == pct
                        Box(
                            modifier = Modifier
                                .clip(onyxRadius.fieldShape)
                                .background(if (active) colors.accentIndigo else colors.surfaceVariant)
                                .border(0.7.dp, if (active) Color.Transparent else colors.border, onyxRadius.fieldShape)
                                .clickable(enabled = !isSaving) {
                                    updatePatch(buildJsonObject { put("threshold_percent", pct.toDouble()) })
                                }
                                .padding(horizontal = 10.dp, vertical = 5.dp)
                        ) {
                            Text(
                                text = "≤$pct%",
                                fontSize = 11.sp,
                                style = OnyxType.tabular,
                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (active) colors.onAccent else colors.textSecondary
                            )
                        }
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                        Text(
                            text = when (currentLang) {
                                L10n.AppLang.EN -> "Wait Until Idle"
                                L10n.AppLang.JA -> "実行完了まで待機"
                                L10n.AppLang.ZH_HANT -> "僅在閒置時切換"
                                L10n.AppLang.ZH -> "仅在空闲时切换"
                            },
                            fontSize = 13.sp,
                            color = colors.textPrimary
                        )
                        Text(
                            text = when (currentLang) {
                                L10n.AppLang.EN -> "Avoid restarting IDE while a task is running"
                                L10n.AppLang.JA -> "タスク実行中の IDE 再起動を防止します"
                                L10n.AppLang.ZH_HANT -> "避免在任務執行中重新啟動 Antigravity"
                                L10n.AppLang.ZH -> "避免在任务执行中重启 Antigravity"
                            },
                            fontSize = 11.sp,
                            color = colors.textMuted
                        )
                    }
                    Switch(
                        checked = cfg.waitUntilIdle,
                        enabled = !isSaving,
                        onCheckedChange = { checked ->
                            updatePatch(buildJsonObject { put("wait_until_idle", checked) })
                        },
                        colors = onyxSwitchColors()
                    )
                }

                state?.status?.reason?.takeIf { it.isNotBlank() }?.let { reason ->
                    Text(
                        text = reason,
                        fontSize = 11.sp,
                        color = colors.textMuted
                    )
                }
                errorMsg?.let { err ->
                    Text(
                        text = err,
                        fontSize = 11.sp,
                        color = colors.accentRed
                    )
                }
            }
        }
    }
}

private fun maskEmail(email: String): String {
    val parts = email.split("@")
    if (parts.size != 2) return email
    val local = parts[0]
    val domain = parts[1]

    val maskedLocal = if (local.length <= 2) {
        "${local.first()}*"
    } else {
        "${local.first()}${local.drop(1).dropLast(1).map { '*' }.joinToString("")}${local.last()}"
    }

    val dotIdx = domain.lastIndexOf('.')
    if (dotIdx > 0) {
        val domainName = domain.substring(0, dotIdx)
        val domainExt = domain.substring(dotIdx)
        val maskedDomain = if (domainName.length <= 2) {
            "${domainName.first()}*"
        } else {
            "${domainName.first()}${domainName.drop(1).dropLast(1).map { '*' }.joinToString("")}${domainName.last()}"
        }
        return "$maskedLocal@$maskedDomain$domainExt"
    }
    return "$maskedLocal@$domain"
}

