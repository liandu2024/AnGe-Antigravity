package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import androidx.compose.animation.core.*
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.AcUnit
import androidx.compose.material.icons.filled.AddCircleOutline
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.Compress
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material.icons.outlined.DonutLarge
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ContextMeterItem
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.OnyxType
import java.util.Locale

@Composable
fun ContextRingCapsule(
    meter: ContextMeterItem?,
    isRunning: Boolean,
    hasPendingInteraction: Boolean = false,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    if (meter == null) return
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val pct = meter.percentage.coerceIn(0.0, 100.0)
    val isMissStreak = meter.isCacheMissStreak()
    val staleIdleMins = meter.staleIdleMinutes(
        isRunning = isRunning,
        hasPendingInteraction = hasPendingInteraction
    )
    val hasCacheWarning = isMissStreak || staleIdleMins != null
    val ringColor = when {
        meter.isOverflow || pct >= 90.0 -> colors.accentRed
        pct >= 70.0 || hasCacheWarning -> colors.accentOrange
        else -> colors.accentGreen
    }
    val shouldPulse = isRunning && (meter.isOverflow || pct >= 90.0)
    val pulseTransition = rememberInfiniteTransition(label = "contextPulse")
    val pulseAlpha by pulseTransition.animateFloat(
        initialValue = 1f,
        targetValue = if (shouldPulse) 0.55f else 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 700, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "contextPulseAlpha"
    )

    Row(
        modifier = modifier
            .graphicsLayer { alpha = pulseAlpha }
            .clip(onyxRadius.fieldShape)
            .background(ringColor.copy(alpha = 0.12f))
            .border(0.6.dp, ringColor.copy(alpha = 0.35f), onyxRadius.fieldShape)
            .clickable(onClick = onClick)
            .padding(horizontal = 7.dp, vertical = 2.5.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp)
    ) {
        Box(
            modifier = Modifier.size(14.dp),
            contentAlignment = Alignment.Center
        ) {
            Canvas(modifier = Modifier.fillMaxSize()) {
                val strokeWidth = 2.2.dp.toPx()
                drawArc(
                    color = ringColor.copy(alpha = 0.22f),
                    startAngle = -90f,
                    sweepAngle = 360f,
                    useCenter = false,
                    style = Stroke(width = strokeWidth, cap = StrokeCap.Round)
                )
                drawArc(
                    color = ringColor,
                    startAngle = -90f,
                    sweepAngle = (pct.toFloat() / 100f) * 360f,
                    useCenter = false,
                    style = Stroke(width = strokeWidth, cap = StrokeCap.Round)
                )
            }
        }
        Text(
            text = "${pct.toInt()}%",
            fontSize = 11.sp,
            fontWeight = FontWeight.Bold,
            style = OnyxType.tabular,
            color = ringColor
        )
        if (isMissStreak) {
            Icon(
                imageVector = Icons.Default.Warning,
                contentDescription = "Cache Miss",
                tint = colors.accentOrange,
                modifier = Modifier.size(10.dp)
            )
        } else if (staleIdleMins != null) {
            Icon(
                imageVector = Icons.Default.AcUnit,
                contentDescription = "Cold Cache",
                tint = colors.accentOrange,
                modifier = Modifier.size(10.dp)
            )
        }
        if (meter.tokensPerSecond > 0.1 && (isRunning || meter.streamingDurationSec > 0.0)) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(1.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Bolt,
                    contentDescription = "TPS",
                    tint = colors.accentOrange,
                    modifier = Modifier.size(11.dp)
                )
                Text(
                    text = String.format(Locale.US, "%.0f t/s", meter.tokensPerSecond),
                    fontSize = 11.sp,
                    fontWeight = FontWeight.SemiBold,
                    style = OnyxType.tabular,
                    color = colors.textSecondary
                )
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ContextAuditSheet(
    meter: ContextMeterItem,
    isRunning: Boolean = false,
    hasPendingInteraction: Boolean = false,
    canCompact: Boolean,
    onCompact: () -> Unit,
    onStartNewSession: () -> Unit,
    onJumpToMessage: ((String) -> Unit)? = null,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val pct = meter.percentage.coerceIn(0.0, 100.0)
    val isMissStreak = meter.isCacheMissStreak()
    val staleIdleMins = meter.staleIdleMinutes(
        isRunning = isRunning,
        hasPendingInteraction = hasPendingInteraction
    )
    val hasCacheWarning = isMissStreak || staleIdleMins != null
    val statusAccent = when {
        meter.isOverflow || pct >= 90.0 -> colors.accentRed
        pct >= 70.0 || hasCacheWarning -> colors.accentOrange
        else -> null
    }

    val hitRate = meter.effectiveCacheHitRate()
    val sessionHitRate = meter.effectiveSessionCacheHitRate()
    val sessionCostDisplay = if (meter.sessionCostUsd >= 0.01) {
        String.format(Locale.US, "≈ $%.2f", meter.sessionCostUsd)
    } else {
        null
    }
    val cacheHitColor = if (isMissStreak || (hitRate != null && meter.usedTokens >= 24_000L && hitRate < 20.0)) {
        colors.accentOrange
    } else {
        colors.textPrimary
    }

    val hasSessionTotals = meter.hasSessionTotals()
    var selectedSegment by remember { mutableIntStateOf(0) } // 0 = 本轮分布, 1 = 会话累计
    var breakdownExpanded by remember { mutableStateOf(false) }

    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        sheetMaxWidth = Dp.Unspecified,
        containerColor = Color.Transparent,
        shape = RectangleShape,
        tonalElevation = 0.dp,
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) },
        modifier = Modifier
            .fillMaxWidth()
            .fillMaxHeight()
    ) {
        TallSheetBody(containerColor = colors.background, onDismiss = onDismiss) {
            SheetGrabHandle(color = colors.textMuted.copy(alpha = 0.30f))

            OnyxSheetHeader(
                title = "实时上下文".loc,
                subtitle = "物理窗口与 Token 遥测".loc,
                titleBadge = if (meter.compacted) {
                    {
                        OnyxMonochromeBadge(
                            text = "已压缩".loc,
                            accentColor = colors.accentGreen
                        )
                    }
                } else null,
                onDone = onDismiss
            )

            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 16.dp)
                    .padding(top = 4.dp, bottom = 20.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                // 1. 窗口英雄卡：大号 tnum 读数 + 百分比微标 + 三段式进度条 + 底边 3 列细竖线遥测条
                OnyxGroupedCard {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Text(
                                text = "当前上下文窗口".loc,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textSecondary
                            )
                            OnyxMonochromeBadge(
                                text = String.format(Locale.US, "%.1f%%", pct),
                                accentColor = statusAccent
                            )
                        }

                        Text(
                            text = buildAnnotatedString {
                                withStyle(
                                    SpanStyle(
                                        fontSize = 26.sp,
                                        fontWeight = FontWeight.Bold,
                                        color = colors.textPrimary
                                    )
                                ) {
                                    append(String.format(Locale.US, "%,d", meter.usedTokens))
                                }
                                withStyle(
                                    SpanStyle(
                                        fontSize = 13.sp,
                                        fontWeight = FontWeight.Normal,
                                        color = colors.textMuted
                                    )
                                ) {
                                    append(" / ${formatTokensCompact(meter.maxTokens)} tokens")
                                }
                            },
                            style = OnyxType.tabular,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )

                        // 三段式分段进度条 (Cache / Prompt / Output)
                        SegmentedContextBar(
                            usedTokens = meter.usedTokens,
                            maxTokens = meter.maxTokens,
                            cacheReadTokens = meter.cacheReadTokens,
                            inputTokens = meter.inputTokens,
                            outputTokens = meter.outputTokens + meter.thinkingTokens,
                            pct = pct,
                            overflowAccent = statusAccent
                        )

                        // 进度条紧凑摘要行
                        val barSummary = buildString {
                            if (hitRate != null) {
                                append("${"缓存命中".loc} ${Math.round(hitRate)}%")
                                append(" · ")
                            }
                            append("${"输入".loc} ${formatTokensCompact(meter.inputTokens)}")
                            append(" · ")
                            append("${"输出".loc} ${formatTokensCompact(meter.outputTokens + meter.thinkingTokens)}")
                        }
                        Text(
                            text = barSummary,
                            fontSize = 12.sp,
                            style = OnyxType.tabular,
                            color = colors.textMuted,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }

                    OnyxHairlineDivider()

                    // 底边 3 列细竖线遥测条：首字延迟 / 输出速度 / 生成耗时
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(IntrinsicSize.Min)
                    ) {
                        TelemetryColumnCell(
                            label = "首字延迟".loc,
                            value = if (meter.timeToFirstTokenSec > 0) String.format(Locale.US, "%.2fs", meter.timeToFirstTokenSec) else "--",
                            modifier = Modifier.weight(1f)
                        )
                        Box(
                            modifier = Modifier
                                .width(0.5.dp)
                                .fillMaxHeight()
                                .background(colors.separator.copy(alpha = 0.5f))
                        )
                        TelemetryColumnCell(
                            label = "输出速度".loc,
                            value = if (meter.tokensPerSecond > 0) String.format(Locale.US, "%.1f t/s", meter.tokensPerSecond) else "--",
                            modifier = Modifier.weight(1f)
                        )
                        Box(
                            modifier = Modifier
                                .width(0.5.dp)
                                .fillMaxHeight()
                                .background(colors.separator.copy(alpha = 0.5f))
                        )
                        TelemetryColumnCell(
                            label = "生成耗时".loc,
                            value = if (meter.streamingDurationSec > 0) String.format(Locale.US, "%.2fs", meter.streamingDurationSec) else "--",
                            modifier = Modifier.weight(1f)
                        )
                    }
                }

                // 2. 本轮分布 / 会话累计 双分段控制器 + 明细分组卡
                if (hasSessionTotals) {
                    val sessionTabLabel = if (meter.sessionSteps > 0) {
                        "${"会话累计".loc} · ${"%d 步".loc(meter.sessionSteps)}"
                    } else {
                        "会话累计".loc
                    }
                    OnyxSegmentedControl(
                        labels = listOf("本轮分布".loc, sessionTabLabel),
                        selectedIndex = selectedSegment,
                        onSelect = { selectedSegment = it }
                    )
                }

                val showingSession = hasSessionTotals && selectedSegment == 1
                val displayPrompt = if (showingSession) meter.sessionInputTokens else meter.inputTokens
                val displayCache = if (showingSession) meter.sessionCacheReadTokens else meter.cacheReadTokens
                val displayOutput = if (showingSession) meter.sessionOutputTokens else meter.outputTokens
                val displayThinking = if (showingSession) meter.sessionThinkingTokens else meter.thinkingTokens
                val displayHitRate = if (showingSession) sessionHitRate else hitRate

                OnyxGroupedCard {
                    ContextDetailMetricRow(
                        label = "输入 Tokens (Prompt)".loc,
                        value = String.format(Locale.US, "%,d", displayPrompt)
                    )
                    OnyxHairlineDivider(startIndent = 14.dp)
                    ContextDetailMetricRow(
                        label = "缓存命中 (Cache Read)".loc,
                        value = String.format(Locale.US, "%,d", displayCache),
                        badgeText = displayHitRate?.let { "${Math.round(it)}%" },
                        valueColor = if (!showingSession) cacheHitColor else colors.textPrimary
                    )
                    OnyxHairlineDivider(startIndent = 14.dp)
                    ContextDetailMetricRow(
                        label = "模型输出 (Output)".loc,
                        value = String.format(Locale.US, "%,d", displayOutput)
                    )
                    OnyxHairlineDivider(startIndent = 14.dp)
                    ContextDetailMetricRow(
                        label = "深度思考 (Thinking)".loc,
                        value = String.format(Locale.US, "%,d", displayThinking)
                    )
                    if (hasSessionTotals) {
                        val totalTokens = meter.sessionTotalTokens.takeIf { it > 0L }
                            ?: (meter.sessionInputTokens + meter.sessionCacheReadTokens + meter.sessionOutputTokens + meter.sessionThinkingTokens)
                        val footerSummary = buildString {
                            append("${"本会话累计".loc} ${formatTokensCompact(totalTokens)} tokens")
                            if (sessionCostDisplay != null) {
                                append(" · ${"估算".loc} $sessionCostDisplay")
                            }
                        }
                        OnyxHairlineDivider()
                        Text(
                            text = footerSummary,
                            fontSize = 12.sp,
                            style = OnyxType.tabular,
                            color = colors.textMuted,
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 14.dp, vertical = 10.dp)
                        )
                    }
                }

                // 3. 缓存异常或上限告警条
                if (isMissStreak) {
                    val streak = maxOf(meter.cacheMissStreak, 2)
                    val uncached = formatTokensCompact(if (meter.cacheMissTokens > 0L) meter.cacheMissTokens else meter.inputTokens)
                    AuditCacheNoticeBanner(
                        icon = Icons.Default.Warning,
                        text = formatCacheMissNotice(streak, uncached)
                    )
                } else if (staleIdleMins != null) {
                    AuditCacheNoticeBanner(
                        icon = Icons.Default.AcUnit,
                        text = formatStaleCacheNotice(staleIdleMins, formatTokensCompact(meter.usedTokens))
                    )
                } else if (meter.isOverflow || pct >= 95.0) {
                    AuditCacheNoticeBanner(
                        icon = Icons.Default.Warning,
                        text = formatCompactionFullNotice(Math.round(pct).toInt())
                    )
                } else if (pct >= 75.0) {
                    AuditCacheNoticeBanner(
                        icon = Icons.Default.Compress,
                        text = formatCompactionApproachingNotice(Math.round(pct).toInt())
                    )
                }

                // 4. 线性旋转 chevron 折叠卡片「上下文占用分布」
                val breakdown = meter.breakdown
                if (breakdown != null && breakdown.categories.isNotEmpty()) {
                    OnyxGroupedCard {
                        OnyxDisclosureRow(
                            title = "上下文占用分布".loc,
                            leadingIcon = Icons.Outlined.DonutLarge,
                            trailingSummary = "系统 · 历史 · 工具".loc,
                            expanded = breakdownExpanded,
                            onToggle = { breakdownExpanded = !breakdownExpanded }
                        ) {
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(14.dp),
                                verticalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                fun categoryColor(key: String): Color = when (key) {
                                    "tools" -> colors.accentOrange
                                    "conversation" -> colors.accentBlue
                                    "thinking" -> colors.accentIndigo
                                    else -> colors.textMuted
                                }
                                fun categoryLabel(key: String): String = when (key) {
                                    "tools" -> when (L10n.currentLang) {
                                        L10n.AppLang.EN -> "Tools & Output"
                                        L10n.AppLang.JA -> "ツール出力"
                                        L10n.AppLang.ZH_HANT -> "工具與指令"
                                        L10n.AppLang.ZH -> "工具与命令"
                                    }
                                    "conversation" -> when (L10n.currentLang) {
                                        L10n.AppLang.EN -> "Conversation"
                                        L10n.AppLang.JA -> "会話履歴"
                                        L10n.AppLang.ZH_HANT -> "對話正文"
                                        L10n.AppLang.ZH -> "对话正文"
                                    }
                                    "thinking" -> when (L10n.currentLang) {
                                        L10n.AppLang.EN -> "Thinking"
                                        L10n.AppLang.JA -> "思考プロセス"
                                        L10n.AppLang.ZH_HANT -> "深度思考"
                                        L10n.AppLang.ZH -> "深度思考"
                                    }
                                    else -> when (L10n.currentLang) {
                                        L10n.AppLang.EN -> "System & Files"
                                        L10n.AppLang.JA -> "システム・添付"
                                        L10n.AppLang.ZH_HANT -> "系統與附件"
                                        L10n.AppLang.ZH -> "系统与附件"
                                    }
                                }

                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .height(6.dp)
                                        .clip(CircleShape),
                                    horizontalArrangement = Arrangement.spacedBy(2.dp)
                                ) {
                                    breakdown.categories.filter { it.percent > 0.2 }.forEach { cat ->
                                        Box(
                                            modifier = Modifier
                                                .weight(cat.percent.toFloat().coerceAtLeast(1.5f))
                                                .fillMaxHeight()
                                                .clip(CircleShape)
                                                .background(categoryColor(cat.key))
                                        )
                                    }
                                }

                                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    breakdown.categories.forEach { cat ->
                                        Row(
                                            modifier = Modifier.fillMaxWidth(),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .size(7.dp)
                                                    .clip(CircleShape)
                                                    .background(categoryColor(cat.key))
                                            )
                                            Text(
                                                text = categoryLabel(cat.key),
                                                fontSize = 13.sp,
                                                color = colors.textSecondary,
                                                modifier = Modifier.weight(1f)
                                            )
                                            Text(
                                                text = formatTokensCompact(cat.tokens),
                                                fontSize = 12.sp,
                                                style = OnyxType.tabular,
                                                fontWeight = FontWeight.SemiBold,
                                                color = colors.textPrimary
                                            )
                                            Text(
                                                text = String.format(Locale.US, "%.0f%%", cat.percent),
                                                fontSize = 12.sp,
                                                style = OnyxType.tabular,
                                                color = colors.textMuted,
                                                modifier = Modifier.width(36.dp)
                                            )
                                        }
                                    }
                                }

                                if (breakdown.topConsumers.isNotEmpty()) {
                                    OnyxHairlineDivider()
                                    Text(
                                        text = when (L10n.currentLang) {
                                            L10n.AppLang.EN -> "Top 3 Heaviest Steps"
                                            L10n.AppLang.JA -> "消費量 Top 3 ステップ"
                                            L10n.AppLang.ZH_HANT -> "佔用最高 Top 3"
                                            L10n.AppLang.ZH -> "占用最高 Top 3"
                                        },
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = colors.textMuted
                                    )
                                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                        breakdown.topConsumers.take(3).forEachIndexed { idx, consumer ->
                                            val targetId = consumer.messageId?.takeIf { it.isNotBlank() }
                                            val clickable = targetId != null && onJumpToMessage != null
                                            Row(
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .clip(onyxRadius.fieldShape)
                                                    .background(colors.surfaceVariant)
                                                    .border(0.5.dp, colors.border, onyxRadius.fieldShape)
                                                    .then(
                                                        if (clickable) {
                                                            Modifier.clickable {
                                                                onDismiss()
                                                                onJumpToMessage?.invoke(targetId!!)
                                                            }
                                                        } else {
                                                            Modifier
                                                        }
                                                    )
                                                    .padding(horizontal = 10.dp, vertical = 8.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                                            ) {
                                                Text(
                                                    text = "#${idx + 1}",
                                                    fontSize = 11.sp,
                                                    style = OnyxType.tabular,
                                                    fontWeight = FontWeight.Bold,
                                                    color = colors.textMuted
                                                )
                                                Text(
                                                    text = consumer.label.ifBlank { consumer.kind },
                                                    fontSize = 12.sp,
                                                    color = colors.textPrimary,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis,
                                                    modifier = Modifier.weight(1f)
                                                )
                                                Text(
                                                    text = "~${formatTokensCompact(consumer.tokens)}",
                                                    fontSize = 11.sp,
                                                    style = OnyxType.tabular,
                                                    fontWeight = FontWeight.SemiBold,
                                                    color = colors.textSecondary
                                                )
                                                if (clickable) {
                                                    Icon(
                                                        imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                                        contentDescription = null,
                                                        tint = colors.textMuted,
                                                        modifier = Modifier.size(14.dp)
                                                    )
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // 5. 底部固定栏：实黑 `/compact` 压缩主按钮 + 可选微描边新会话按钮
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(colors.surface)
            ) {
                OnyxHairlineDivider()
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .navigationBarsPadding()
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    if (canCompact) {
                        OnyxOutlineActionButton(
                            label = "新会话".loc,
                            icon = Icons.Default.AddCircleOutline,
                            onClick = {
                                onDismiss()
                                onStartNewSession()
                            },
                            modifier = Modifier.height(46.dp)
                        )
                        Button(
                            onClick = {
                                onDismiss()
                                onCompact()
                            },
                            colors = onyxPrimaryButtonColors(),
                            shape = onyxRadius.fieldShape,
                            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 10.dp),
                            modifier = Modifier
                                .weight(1f)
                                .height(46.dp)
                        ) {
                            CompactChevronsIcon(
                                modifier = Modifier.size(15.dp),
                                tint = colors.onAccent
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Text(
                                text = "压缩上下文 (/compact)".loc,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                softWrap = false,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    } else {
                        OnyxPrimaryActionButton(
                            label = "开启新会话".loc,
                            icon = Icons.Default.AddCircleOutline,
                            onClick = {
                                onDismiss()
                                onStartNewSession()
                            },
                            height = 46.dp,
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun SegmentedContextBar(
    usedTokens: Long,
    maxTokens: Long,
    cacheReadTokens: Long,
    inputTokens: Long,
    outputTokens: Long,
    pct: Double,
    overflowAccent: Color?
) {
    val colors = AntigravityTheme.colors
    val fillFraction = (pct.toFloat() / 100f).coerceIn(0.015f, 1f)
    val safeCache = cacheReadTokens.coerceAtLeast(0L)
    val safePrompt = inputTokens.coerceAtLeast(0L)
    val safeOutput = outputTokens.coerceAtLeast(0L)
    val breakdownSum = safeCache + safePrompt + safeOutput

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .height(6.dp)
            .clip(CircleShape)
            .background(colors.tertiaryBackground)
    ) {
        if (breakdownSum > 0L && usedTokens > 0L && maxTokens > 0L && overflowAccent == null) {
            Row(
                modifier = Modifier
                    .fillMaxWidth(fillFraction)
                    .fillMaxHeight()
                    .clip(CircleShape),
                horizontalArrangement = Arrangement.spacedBy(1.5.dp)
            ) {
                if (safeCache > 0L) {
                    Box(
                        modifier = Modifier
                            .weight(safeCache.toFloat())
                            .fillMaxHeight()
                            .background(colors.accentIndigo)
                    )
                }
                if (safePrompt > 0L) {
                    Box(
                        modifier = Modifier
                            .weight(safePrompt.toFloat().coerceAtLeast(breakdownSum * 0.02f))
                            .fillMaxHeight()
                            .background(colors.accentBlue)
                    )
                }
                if (safeOutput > 0L) {
                    Box(
                        modifier = Modifier
                            .weight(safeOutput.toFloat().coerceAtLeast(breakdownSum * 0.015f))
                            .fillMaxHeight()
                            .background(colors.accentBlue.copy(alpha = 0.42f))
                    )
                }
            }
        } else {
            Box(
                modifier = Modifier
                    .fillMaxWidth(fillFraction)
                    .fillMaxHeight()
                    .clip(CircleShape)
                    .background(overflowAccent ?: colors.accentIndigo)
            )
        }
    }
}

@Composable
private fun TelemetryColumnCell(
    label: String,
    value: String,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    Column(
        modifier = modifier.padding(horizontal = 12.dp, vertical = 11.dp),
        verticalArrangement = Arrangement.spacedBy(3.dp)
    ) {
        Text(
            text = label,
            fontSize = 11.sp,
            color = colors.textMuted,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
        Text(
            text = value,
            fontSize = 14.sp,
            fontWeight = FontWeight.SemiBold,
            style = OnyxType.tabular,
            color = colors.textPrimary,
            maxLines = 1,
            softWrap = false
        )
    }
}

@Composable
private fun ContextDetailMetricRow(
    label: String,
    value: String,
    badgeText: String? = null,
    valueColor: Color? = null
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp, vertical = 12.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = label,
            fontSize = 14.sp,
            color = colors.textPrimary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f).padding(end = 10.dp)
        )
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            if (!badgeText.isNullOrBlank()) {
                OnyxMonochromeBadge(text = badgeText)
            }
            Text(
                text = value,
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                style = OnyxType.tabular,
                color = valueColor ?: colors.textPrimary,
                maxLines = 1,
                softWrap = false
            )
        }
    }
}

@Composable
private fun AuditCacheNoticeBanner(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    text: String
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(onyxRadius.fieldShape)
            .background(colors.accentOrange.copy(alpha = if (colors.isDark) 0.14f else 0.10f))
            .border(0.7.dp, colors.accentOrange.copy(alpha = 0.30f), onyxRadius.fieldShape)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.Top
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = colors.accentOrange,
            modifier = Modifier
                .padding(top = 1.dp)
                .size(14.dp)
        )
        Text(
            text = text,
            fontSize = 12.sp,
            lineHeight = 17.sp,
            color = colors.textPrimary.copy(alpha = 0.88f)
        )
    }
}

private fun formatIdleDurationText(minutes: Int): String {
    val hours = minutes / 60
    val rem = minutes % 60
    return when (L10n.currentLang) {
        L10n.AppLang.EN -> when {
            minutes < 60 -> "$minutes min"
            rem == 0 -> "${hours}h"
            else -> "${hours}h ${rem}m"
        }
        L10n.AppLang.JA -> when {
            minutes < 60 -> "$minutes 分"
            rem == 0 -> "$hours 時間"
            else -> "$hours 時間 $rem 分"
        }
        L10n.AppLang.ZH_HANT -> when {
            minutes < 60 -> "$minutes 分鐘"
            rem == 0 -> "$hours 小時"
            else -> "$hours 小時 $rem 分鐘"
        }
        L10n.AppLang.ZH -> when {
            minutes < 60 -> "$minutes 分钟"
            rem == 0 -> "$hours 小时"
            else -> "$hours 小时 $rem 分钟"
        }
    }
}

private fun formatCacheMissNotice(streak: Int, uncached: String): String = when (L10n.currentLang) {
    L10n.AppLang.EN -> "$streak consecutive cache misses ($uncached uncached input) may drain weekly quota faster. Consider compacting or starting a new session."
    L10n.AppLang.JA -> "直近 $streak ステップ連続でキャッシュ未命中（再計算 $uncached）。週間クォータを急消費する恐れがあります。圧縮または新規チャットをおすすめします。"
    L10n.AppLang.ZH_HANT -> "近 $streak 步均未命中快取（累計重算 $uncached），可能正在加速消耗週額度，建議壓縮或開啟新對話。"
    L10n.AppLang.ZH -> "近 $streak 步均未命中缓存（累计重算 $uncached），可能正在加速消耗周额度，建议压缩或开启新会话。"
}

private fun formatStaleCacheNotice(minutes: Int, usedText: String): String {
    val idleText = formatIdleDurationText(minutes)
    return when (L10n.currentLang) {
        L10n.AppLang.EN -> "Idle for $idleText — prompt cache for ~$usedText context may have expired. Continuing may recompute full input; consider compacting or starting a new session."
        L10n.AppLang.JA -> "$idleText 間アイドル状態です。約 $usedText のキャッシュが失効している可能性があります。このまま続行すると入力を再計算するため、圧縮または新規チャットをおすすめします。"
        L10n.AppLang.ZH_HANT -> "已閒置 $idleText，約 $usedText 上下文快取可能已失效；直接續聊將重算輸入額度，建議先壓縮或開啟新對話。"
        L10n.AppLang.ZH -> "已闲置 $idleText，约 $usedText 上下文缓存可能已失效；直接续聊将重算输入额度，建议先压缩或开启新会话。"
    }
}

private fun formatSessionTotalsHeader(steps: Int): String = when (L10n.currentLang) {
    L10n.AppLang.EN -> if (steps > 0) "Session Total · $steps steps" else "Session Total"
    L10n.AppLang.JA -> if (steps > 0) "セッション累計 · $steps ステップ" else "セッション累計"
    L10n.AppLang.ZH_HANT -> if (steps > 0) "本對話累計 · $steps 步" else "本對話累計"
    L10n.AppLang.ZH -> if (steps > 0) "本会话累计 · $steps 步" else "本会话累计"
}

private fun formatCompactionFullNotice(pct: Int): String = when (L10n.currentLang) {
    L10n.AppLang.EN -> "Context window is nearly full ($pct%) — auto-compaction or truncation may trigger at any time. Consider compacting now or starting a new session."
    L10n.AppLang.JA -> "コンテキスト上限間近（$pct%）です。自動圧縮や切り詰めが発生する恐れがあるため、今すぐ圧縮するか新規チャットをおすすめします。"
    L10n.AppLang.ZH_HANT -> "上下文視窗已接近上限（$pct%），隨時可能觸發自動壓縮或截斷，建議先一鍵壓縮保留關鍵上下文，或開啟新對話。"
    L10n.AppLang.ZH -> "上下文窗口已接近上限（$pct%），随时可能触发自动压缩或截断，建议先一键压缩保留关键上下文，或开启新会话。"
}

private fun formatCompactionApproachingNotice(pct: Int): String = when (L10n.currentLang) {
    L10n.AppLang.EN -> "Context is at $pct%, approaching auto-compaction. Compacting before the next long step helps avoid redundant input cost."
    L10n.AppLang.JA -> "コンテキスト使用率が $pct% に達し、自動圧縮のしきい値に近づいています。長い作業の前に圧縮すると再入力コストを抑えられます。"
    L10n.AppLang.ZH_HANT -> "上下文已用 $pct%，臨近自動壓縮閾值；繼續長任務前建議先一鍵壓縮，減少後續重複輸入消耗。"
    L10n.AppLang.ZH -> "上下文已用 $pct%，临近自动压缩阈值；继续长任务前建议先一键压缩，减少后续重复输入消耗。"
}

@Composable
fun RescueBubbleCard(
    errorText: String,
    onCompactClick: (() -> Unit)?,
    onStartNewSessionClick: (() -> Unit)?,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp)
            .clip(onyxRadius.cardShape)
            .background(colors.accentOrange.copy(alpha = if (colors.isDark) 0.14f else 0.09f))
            .border(1.dp, colors.accentOrange.copy(alpha = 0.35f), onyxRadius.cardShape)
            .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(28.dp)
                    .clip(CircleShape)
                    .background(colors.accentOrange.copy(alpha = 0.18f)),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.Default.Warning,
                    contentDescription = "Context Overflow",
                    tint = colors.accentOrange,
                    modifier = Modifier.size(16.dp)
                )
            }
            Column(verticalArrangement = Arrangement.spacedBy(1.dp)) {
                Text(
                    text = "上下文窗口已触及上限".loc,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    color = colors.accentOrange
                )
                Text(
                    text = "建议立即压缩历史对话或开启新会话继续工作".loc,
                    fontSize = 12.sp,
                    color = colors.textSecondary
                )
            }
        }

        if (errorText.isNotBlank()) {
            Text(
                text = errorText,
                fontSize = 11.sp,
                fontFamily = FontFamily.Monospace,
                color = colors.textMuted,
                maxLines = 3
            )
        }

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            if (onCompactClick != null) {
                Button(
                    onClick = onCompactClick,
                    colors = onyxPrimaryButtonColors(),
                    shape = onyxRadius.fieldShape,
                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 6.dp),
                    modifier = Modifier.weight(1f)
                ) {
                    CompactChevronsIcon(
                        modifier = Modifier.size(13.dp),
                        tint = colors.onAccent
                    )
                    Spacer(modifier = Modifier.width(5.dp))
                    Text("一键压缩 /compact".loc, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                }
            }
            if (onStartNewSessionClick != null) {
                OnyxOutlineActionButton(
                    label = "开启新会话".loc,
                    onClick = onStartNewSessionClick,
                    compact = true,
                    modifier = Modifier.weight(1f)
                )
            }
        }
    }
}

/**
 * 客户端风格的一键压缩上下收缩双箭头图标（chevron.down + chevron.up）
 */
@Composable
fun CompactChevronsIcon(
    modifier: Modifier = Modifier,
    tint: Color = LocalContentColor.current
) {
    Canvas(modifier = modifier) {
        val w = size.width
        val h = size.height
        val strokeWidth = 1.6f.dp.toPx()

        // Top chevron pointing down (v)
        val topPath = Path().apply {
            moveTo(w * 0.16f, h * 0.22f)
            lineTo(w * 0.5f, h * 0.44f)
            lineTo(w * 0.84f, h * 0.22f)
        }
        drawPath(
            path = topPath,
            color = tint,
            style = Stroke(width = strokeWidth, cap = StrokeCap.Round, join = StrokeJoin.Round)
        )

        // Bottom chevron pointing up (^)
        val bottomPath = Path().apply {
            moveTo(w * 0.16f, h * 0.78f)
            lineTo(w * 0.5f, h * 0.56f)
            lineTo(w * 0.84f, h * 0.78f)
        }
        drawPath(
            path = bottomPath,
            color = tint,
            style = Stroke(width = strokeWidth, cap = StrokeCap.Round, join = StrokeJoin.Round)
        )
    }
}
