package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.MenuBook
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.DailyTokenRecord
import com.antigravity.mobile.data.model.ModelTokenBreakdown
import com.antigravity.mobile.data.model.TokenHistoryResponse
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.OnyxType
import com.antigravity.mobile.ui.theme.AppColors
import java.text.SimpleDateFormat
import java.util.*

@Composable
fun TokenHistoryTabContent(
    tokenHistory: TokenHistoryResponse?,
    isLoading: Boolean,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
    selectedDate: String? = null,
    onSelectDate: ((String) -> Unit)? = null,
    selectedChart: TokenHistoryChartType = TokenHistoryChartType.DAILY_BARS,
    onSelectChart: ((TokenHistoryChartType) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    if (tokenHistory == null && isLoading) {
        Box(
            modifier = modifier
                .fillMaxWidth()
                .padding(vertical = 48.dp),
            contentAlignment = Alignment.Center
        ) {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                CircularProgressIndicator(
                    modifier = Modifier.size(22.dp),
                    strokeWidth = 2.dp,
                    color = colors.accentIndigo
                )
                Text(
                    text = "正在统计本地 Transcript Token 历史...".loc,
                    fontSize = 13.sp,
                    color = colors.textSecondary
                )
            }
        }
        return
    }

    if (tokenHistory == null) {
        Box(
            modifier = modifier
                .fillMaxWidth()
                .padding(vertical = 40.dp),
            contentAlignment = Alignment.Center
        ) {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Text(
                    text = "暂无 Token 历史数据".loc,
                    fontSize = 14.sp,
                    color = colors.textSecondary,
                    fontWeight = FontWeight.Medium
                )
                OnyxOutlineActionButton(
                    label = "点击加载".loc,
                    compact = true,
                    onClick = onRetry
                )
            }
        }
        return
    }

    val summary = tokenHistory.summary
    val matrix = tokenHistory.dailyMatrix
    var internalSelectedDate by remember(matrix) {
        mutableStateOf(
            matrix.lastOrNull { it.total > 0 }?.date ?: matrix.lastOrNull()?.date
        )
    }
    val effectiveSelectedDate = selectedDate ?: internalSelectedDate
    val handleSelectDate: (String) -> Unit = { date ->
        if (onSelectDate != null) {
            onSelectDate(date)
        } else {
            internalSelectedDate = date
        }
    }
    val selectedRecord = remember(matrix, effectiveSelectedDate) {
        matrix.firstOrNull { it.date == effectiveSelectedDate }
    }
    var showAllModelsSheet by remember { mutableStateOf(false) }
    val allModels = remember(tokenHistory) { tokenHistory.resolvedModelSummary() }

    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        // KPI 4-grid
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                TokenKpiCard(
                    label = "今日消耗".loc,
                    value = formatTokensCompact(summary.todayTokens),
                    sub = "${summary.activeDays} 活跃日".loc,
                    modifier = Modifier.weight(1f)
                )
                TokenKpiCard(
                    label = "近 7 日".loc,
                    value = formatTokensCompact(summary.last7dTokens),
                    sub = "${summary.totalSteps} 轮采样".loc,
                    modifier = Modifier.weight(1f)
                )
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                TokenKpiCard(
                    label = "累计总 Token".loc,
                    value = formatTokensCompact(summary.totalTokens),
                    sub = "IDE ${formatTokensCompact(summary.desktopTokens)} · CLI ${formatTokensCompact(summary.cliTokens)}",
                    modifier = Modifier.weight(1f)
                )
                val showCny = com.antigravity.mobile.ui.util.L10n.isSimplifiedChinese
                val costSub = when {
                    showCny && summary.monthlyRoiMultiple > 0.0 && summary.planTier.isNotBlank() ->
                        String.format(Locale.US, "≈ ¥%.0f · %s %.1fx", summary.estimatedCostCny, summary.planTier, summary.monthlyRoiMultiple)
                    showCny ->
                        String.format(Locale.US, "≈ ¥%.1f", summary.estimatedCostCny)
                    summary.monthlyRoiMultiple > 0.0 && summary.planTier.isNotBlank() ->
                        String.format(Locale.US, "%s %.1fx", summary.planTier, summary.monthlyRoiMultiple)
                    else -> "USD"
                }
                TokenKpiCard(
                    label = "API 折算".loc,
                    value = String.format(Locale.US, "$%.2f", summary.estimatedCostUsd),
                    sub = costSub,
                    modifier = Modifier.weight(1f)
                )
            }
        }

        // Global Classic Book Equivalent Easter Egg
        val bookEq = remember(tokenHistory, com.antigravity.mobile.ui.util.L10n.currentLang) {
            com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(tokenHistory)
        }
        if (bookEq != null) {
            OnyxGroupedCard {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 14.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(34.dp)
                            .clip(onyxRadius.fieldShape)
                            .background(colors.tertiaryBackground)
                            .border(0.7.dp, colors.border, onyxRadius.fieldShape),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.MenuBook,
                            contentDescription = null,
                            tint = colors.textPrimary,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = bookEq.sentence,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis
                        )
                        Text(
                            text = bookEq.authorOrigin,
                            fontSize = 11.sp,
                            color = colors.textSecondary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }
        }

        // Source ratio pill
        val totalSources = (summary.desktopTokens + summary.cliTokens).coerceAtLeast(1L)
        val desktopPct = ((summary.desktopTokens * 100.0) / totalSources).toInt()
        val cliPct = if (summary.cliTokens > 0) 100 - desktopPct else 0
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(onyxRadius.fieldShape)
                .background(colors.surface)
                .border(0.5.dp, colors.border, onyxRadius.fieldShape)
                .padding(horizontal = 12.dp, vertical = 8.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = "桌面端 Antigravity %1\$d%% · CLI %2\$d%%".loc(desktopPct, cliPct),
                fontSize = 12.sp,
                color = colors.textSecondary,
                fontWeight = FontWeight.Medium
            )
            Text(
                text = selectedChart.statusBarLabel(),
                fontSize = 11.sp,
                color = colors.textMuted
            )
        }

        // Swipeable 3-chart carousel (14d bars / model breakdown / 20w heatmap)
        TokenHistoryChartCarouselCard(
            dailyMatrix = matrix,
            selectedDate = effectiveSelectedDate,
            selectedChart = selectedChart,
            onSelectDate = handleSelectDate,
            onUserSelectChart = { chart -> onSelectChart?.invoke(chart) },
            modelSummary = allModels,
            onOpenAllModels = if (allModels.isNotEmpty()) { { showAllModelsSheet = true } } else null
        )

        // Inline inspector card
        selectedRecord?.let { rec ->
            TokenInspectorCard(record = rec)
        }

        if (tokenHistory.updatedAt > 0) {
            val timeFmt = remember(TimeZone.getDefault().id) {
                SimpleDateFormat("HH:mm:ss", Locale.US).apply {
                    timeZone = TimeZone.getDefault()
                }
            }
            Text(
                text = "本地历史扫描于 %s".loc(timeFmt.format(Date(tokenHistory.updatedAtEpochMs))),
                fontSize = 11.sp,
                color = colors.textMuted,
                modifier = Modifier
                    .fillMaxWidth()
                    .wrapContentWidth(Alignment.CenterHorizontally)
                    .padding(bottom = 12.dp)
            )
        }
    }

    if (showAllModelsSheet && allModels.isNotEmpty()) {
        ModelUsageBreakdownSheet(
            models = allModels,
            grandTotal = allModels.sumOf { it.total }.coerceAtLeast(1L),
            onDismiss = { showAllModelsSheet = false }
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ModelUsageBreakdownSheet(
    models: List<ModelTokenBreakdown>,
    grandTotal: Long,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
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
            Column(
                modifier = Modifier.fillMaxSize()
            ) {
                SheetGrabHandle(colors.textMuted.copy(alpha = 0.30f))
                OnyxSheetHeader(
                    title = "模型用量明细".loc,
                    onDone = onDismiss
                )

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                        .verticalScroll(rememberScrollState())
                        .padding(horizontal = 16.dp)
                        .padding(top = 12.dp, bottom = 24.dp)
                        .navigationBarsPadding(),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    OnyxGroupedCard {
                        models.forEachIndexed { idx, item ->
                            val pct = item.total * 100.0 / grandTotal.toDouble()
                            val dotColor = when (idx % 4) {
                                0 -> colors.textPrimary
                                1 -> colors.accentGreen
                                2 -> colors.accentOrange
                                else -> colors.textSecondary
                            }
                            val hasDetail = item.input > 0L || item.output > 0L || item.cacheRead > 0L || item.thinking > 0L
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 14.dp, vertical = 12.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(7.dp)
                                            .clip(CircleShape)
                                            .background(dotColor)
                                    )
                                    Text(
                                        text = item.model,
                                        fontSize = 13.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = colors.textPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f)
                                    )
                                    Text(
                                        text = formatTokensCompact(item.total),
                                        fontSize = 12.sp,
                                        style = OnyxType.tabular,
                                        fontWeight = FontWeight.Bold,
                                        color = colors.textPrimary
                                    )
                                    Text(
                                        text = String.format(Locale.US, "%.1f%%", pct),
                                        fontSize = 11.sp,
                                        style = OnyxType.tabular,
                                        color = colors.textSecondary
                                    )
                                }

                                if (hasDetail) {
                                    OnyxHairlineDivider()
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        horizontalArrangement = Arrangement.SpaceBetween
                                    ) {
                                        InspectorMetric("Input", formatTokensCompact(item.input))
                                        InspectorMetric("Cache Hit", formatTokensCompact(item.cacheRead))
                                        InspectorMetric("Output", formatTokensCompact(item.output))
                                        InspectorMetric("Thinking", formatTokensCompact(item.thinking))
                                    }
                                    if (item.steps > 0 || item.costUsd > 0.0 || item.medianTps > 0.1) {
                                        Row(
                                            modifier = Modifier.fillMaxWidth(),
                                            horizontalArrangement = Arrangement.SpaceBetween,
                                            verticalAlignment = Alignment.CenterVertically
                                        ) {
                                            val leftMeta = buildString {
                                                append("${item.steps} 轮采样".loc)
                                                if (item.medianTps > 0.1) {
                                                    append(" · ")
                                                    append(String.format(Locale.US, "%.0f t/s", item.medianTps))
                                                    if (item.medianTtftSec > 0.01) {
                                                        append(String.format(Locale.US, " · %.2fs", item.medianTtftSec))
                                                    }
                                                }
                                            }
                                            Text(
                                                text = leftMeta,
                                                fontSize = 11.sp,
                                                style = OnyxType.tabular,
                                                color = colors.textMuted,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                                modifier = Modifier.weight(1f).padding(end = 8.dp)
                                            )
                                            Text(
                                                text = String.format(Locale.US, "$%.3f", item.costUsd),
                                                fontSize = 11.sp,
                                                style = OnyxType.tabular,
                                                color = colors.textSecondary
                                            )
                                        }
                                    }
                                }
                            }
                            if (idx < models.lastIndex) {
                                OnyxHairlineDivider(startIndent = 14.dp)
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun TokenKpiCard(
    label: String,
    value: String,
    sub: String,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    Column(
        modifier = modifier
            .clip(onyxRadius.cardShape)
            .background(colors.surface)
            .border(0.5.dp, colors.border, onyxRadius.cardShape)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(3.dp)
    ) {
        Text(
            text = label,
            fontSize = 11.sp,
            color = colors.textSecondary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
        Text(
            text = value,
            fontSize = 18.sp,
            fontWeight = FontWeight.Bold,
            style = OnyxType.tabular,
            color = colors.textPrimary,
            maxLines = 1
        )
        Text(
            text = sub,
            fontSize = 11.sp,
            color = colors.textMuted,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
    }
}

@Composable
private fun TokenInspectorCard(record: DailyTokenRecord) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    var expandedModel by remember(record.date) { mutableStateOf<String?>(null) }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(onyxRadius.cardShape)
            .background(colors.surface)
            .border(0.5.dp, colors.border, onyxRadius.cardShape)
            .padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = "${record.date} 用量明细".loc,
                fontSize = 13.sp,
                fontWeight = FontWeight.SemiBold,
                color = colors.textPrimary
            )
            Text(
                text = "${formatTokensCompact(record.total)} · ${String.format(Locale.US, "$%.3f", record.costUsd)}",
                fontSize = 12.sp,
                style = OnyxType.tabular,
                fontWeight = FontWeight.SemiBold,
                color = colors.textPrimary
            )
        }

        HorizontalDivider(thickness = 0.5.dp, color = colors.border)

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            InspectorMetric("Input", formatTokensCompact(record.input))
            InspectorMetric("Cache Hit", formatTokensCompact(record.cacheRead))
            InspectorMetric("Output", formatTokensCompact(record.output))
            InspectorMetric("Thinking", formatTokensCompact(record.thinking))
        }

        if (record.models.isNotEmpty()) {
            val allDayModels = remember(record.models) {
                record.models.entries.sortedWith(
                    compareByDescending<Map.Entry<String, Long>> { it.value }.thenBy { it.key }
                )
            }
            HorizontalDivider(thickness = 0.5.dp, color = colors.border)
            Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
                allDayModels.forEach { (model, tokens) ->
                    val detail = record.modelDetails[model]
                    val canExpand = detail != null && (detail.input > 0L || detail.output > 0L || detail.cacheRead > 0L || detail.thinking > 0L)
                    val isExpanded = canExpand && expandedModel == model
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .then(
                                if (canExpand) {
                                    Modifier.clickable {
                                        expandedModel = if (isExpanded) null else model
                                    }
                                } else {
                                    Modifier
                                }
                            ),
                        verticalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Text(
                                text = model,
                                fontSize = 11.sp,
                                color = if (isExpanded) colors.textPrimary else colors.textSecondary,
                                fontWeight = if (isExpanded) FontWeight.Medium else FontWeight.Normal,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )
                            Text(
                                text = formatTokensCompact(tokens),
                                fontSize = 11.sp,
                                style = OnyxType.tabular,
                                color = colors.textPrimary
                            )
                        }
                        if (isExpanded) {
                            val d = detail!!
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(onyxRadius.fieldShape)
                                    .background(colors.background.copy(alpha = 0.65f))
                                    .padding(horizontal = 8.dp, vertical = 5.dp),
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Text(
                                    text = "In ${formatTokensCompact(d.input)}",
                                    fontSize = 11.sp,
                                    style = OnyxType.tabular,
                                    color = colors.textSecondary
                                )
                                Text(
                                    text = "Cache ${formatTokensCompact(d.cacheRead)}",
                                    fontSize = 11.sp,
                                    style = OnyxType.tabular,
                                    color = colors.textSecondary
                                )
                                Text(
                                    text = "Out ${formatTokensCompact(d.output)}",
                                    fontSize = 11.sp,
                                    style = OnyxType.tabular,
                                    color = colors.textSecondary
                                )
                                if (d.thinking > 0L) {
                                    Text(
                                        text = "Think ${formatTokensCompact(d.thinking)}",
                                        fontSize = 11.sp,
                                        style = OnyxType.tabular,
                                        color = colors.textSecondary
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

@Composable
private fun InspectorMetric(label: String, value: String) {
    val colors = AntigravityTheme.colors
    Column(horizontalAlignment = Alignment.Start) {
        Text(text = label, fontSize = 11.sp, color = colors.textMuted)
        Text(
            text = value,
            fontSize = 12.sp,
            style = OnyxType.tabular,
            fontWeight = FontWeight.SemiBold,
            color = colors.textPrimary
        )
    }
}

fun formatTokensCompact(tokens: Long): String {
    return when {
        tokens >= 1_000_000_000L -> String.format(Locale.US, "%.2fB", tokens / 1_000_000_000.0)
        tokens >= 1_000_000L -> String.format(Locale.US, "%.2fM", tokens / 1_000_000.0)
        tokens >= 1_000L -> String.format(Locale.US, "%.1fK", tokens / 1_000.0)
        else -> tokens.toString()
    }
}
