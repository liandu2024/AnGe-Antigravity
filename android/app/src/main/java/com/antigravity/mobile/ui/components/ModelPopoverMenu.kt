package com.antigravity.mobile.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Speed
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import com.antigravity.mobile.data.model.ModelVariant
import com.antigravity.mobile.data.service.ModelPickerQuotaCache
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.util.loc
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Native Antigravity 2.37.0 Anchored Model & Thinking Effort Popover Menu.
 * Positioned directly 6.dp ABOVE the model trigger button (overlapping the composer textarea
 * and outer #F9F9F9 context bar — never separated above the composer with a gap).
 */
@Composable
fun ModelPopoverMenu(
    state: ModelSlidePickerState,
    onSelectModel: (String) -> Unit,
    onOpenQuota: (() -> Unit)? = null,
    isRunning: Boolean = false
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val density = LocalDensity.current
    val haptic = LocalHapticFeedback.current
    val quotaAccount by ModelPickerQuotaCache.account.collectAsState()

    var expandedRowIndex by remember { mutableStateOf<Int?>(null) }
    var overlayOriginInRoot by remember { mutableStateOf(Offset.Zero) }
    var overlaySize by remember { mutableStateOf(IntSize.Zero) }

    LaunchedEffect(state.isPresented, state.activeModelId, state.rows) {
        if (state.isPresented) {
            val idx = state.rows.indexOfFirst { row ->
                row.variantsTopToBottom.any { it.id == state.activeModelId }
            }
            expandedRowIndex = if (idx >= 0 && state.rows[idx].hasSubmenu) idx else null
        } else {
            expandedRowIndex = null
        }
    }

    AnimatedVisibility(
        visible = state.isPresented && state.rows.isNotEmpty(),
        enter = fadeIn(animationSpec = spring(stiffness = Spring.StiffnessMedium)) +
            scaleIn(
                initialScale = 0.96f,
                transformOrigin = TransformOrigin(0.2f, 1f),
                animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMedium)
            ),
        exit = fadeOut(animationSpec = spring(stiffness = Spring.StiffnessMedium)),
        modifier = Modifier
            .fillMaxSize()
            .zIndex(520f)
    ) {
        val hMarginPx = with(density) { 12.dp.toPx() }
        val gapPx = with(density) { 6.dp.toPx() }
        val containerW = (if (overlaySize.width > 0) overlaySize.width else state.containerSize.width)
            .toFloat().coerceAtLeast(with(density) { 320.dp.toPx() })
        val containerH = (if (overlaySize.height > 0) overlaySize.height else state.containerSize.height)
            .toFloat().coerceAtLeast(with(density) { 480.dp.toPx() })
        val isCompactMobile = containerW < with(density) { 680.dp.toPx() }
        val cardWPx = if (isCompactMobile) {
            max(with(density) { 248.dp.toPx() }, containerW - hMarginPx * 2f)
        } else {
            min(with(density) { 340.dp.toPx() }, max(with(density) { 248.dp.toPx() }, containerW - hMarginPx * 2f))
        }
        val localAnchorTop = state.anchorRect.top - overlayOriginInRoot.y
        val localAnchorLeft = state.anchorRect.left - overlayOriginInRoot.x
        val anchorTop = if (state.anchorRect.top > 0f && localAnchorTop > 40f) {
            localAnchorTop
        } else {
            containerH - with(density) { 64.dp.toPx() }
        }
        val maxCardHPx = max(with(density) { 180.dp.toPx() }, min(with(density) { 450.dp.toPx() }, anchorTop - gapPx - with(density) { 16.dp.toPx() }))
        val cardLeftPx = if (isCompactMobile) {
            hMarginPx
        } else {
            min(max(hMarginPx, localAnchorLeft), max(hMarginPx, containerW - cardWPx - hMarginPx))
        }
        val bottomPadPx = max(with(density) { 10.dp.toPx() }, containerH - anchorTop + gapPx)

        val elevatedBg = if (colors.isDark) Color(0xFF181C26) else Color.White
        val selectedBg = if (colors.isDark) Color.White.copy(alpha = 0.095f) else Color(0x120A0A0C)
        val mutedBg = if (colors.isDark) Color.White.copy(alpha = 0.055f) else Color(0x0B0A0A0C)
        val actionBg = if (colors.isDark) Color(0xFFF4F4F5) else Color(0xFF0A0A0C)
        val actionFg = if (colors.isDark) Color(0xFF0A0A0C) else Color.White

        Box(
            modifier = Modifier
                .fillMaxSize()
                .onGloballyPositioned {
                    overlayOriginInRoot = it.positionInRoot()
                    overlaySize = it.size
                }
        ) {
            // Transparent dismissal backdrop
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null
                    ) { state.dismiss() }
            )

            Surface(
                shape = onyxRadius.panelShape,
                color = elevatedBg,
                shadowElevation = 14.dp,
                modifier = Modifier
                    .align(Alignment.BottomStart)
                    .padding(
                        start = with(density) { cardLeftPx.toDp() },
                        bottom = with(density) { bottomPadPx.toDp() }
                    )
                    .width(with(density) { cardWPx.toDp() })
                    .heightIn(max = with(density) { maxCardHPx.toDp() })
                    .border(1.dp, colors.separator, onyxRadius.panelShape)
            ) {
                Column(modifier = Modifier.padding(6.dp)) {
                    // Header row
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 10.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "模型".loc,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                            color = colors.textMuted
                        )
                        if (isRunning) {
                            Text(
                                text = "运行中 · 下轮生效".loc,
                                fontSize = 11.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.accentOrange
                            )
                        }
                    }

                    // Model rows
                    Column(
                        modifier = Modifier
                            .weight(1f, fill = false)
                            .verticalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        state.rows.forEachIndexed { idx, row ->
                            val activeVariant = row.variantsTopToBottom.firstOrNull { it.id == state.activeModelId }
                            val isActive = activeVariant != null
                            val isExpanded = expandedRowIndex == idx && row.hasSubmenu
                            val displayVariant = activeVariant
                                ?: row.variantsTopToBottom.getOrNull(row.defaultVariantIndex)
                                ?: row.variantsTopToBottom.firstOrNull()
                            val effortText = displayVariant?.let { v ->
                                if (row.usesEffortLabels) effortFullText(v) else null
                            }
                            val pct = quotaAccount?.let { acc ->
                                ModelPickerQuotaCache.remainingPercent(
                                    account = acc,
                                    providerKind = row.providerKind,
                                    title = row.title,
                                    variantIds = row.variantsTopToBottom.map { it.id },
                                    weekly = false,
                                    variantRawNames = row.variantsTopToBottom.map { it.rawName },
                                    quotaPools = row.variantsTopToBottom.map { it.quotaPool }
                                )
                            }

                            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(onyxRadius.fieldShape)
                                        .background(
                                            when {
                                                isActive -> selectedBg
                                                isExpanded -> mutedBg
                                                else -> Color.Transparent
                                            }
                                        )
                                        .clickable {
                                            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                            if (!row.hasSubmenu && row.variantsTopToBottom.isNotEmpty()) {
                                                onSelectModel(row.variantsTopToBottom.first().id)
                                                state.dismiss()
                                            } else if (isExpanded) {
                                                val chosen = activeVariant
                                                    ?: row.variantsTopToBottom.getOrNull(row.defaultVariantIndex)
                                                    ?: row.variantsTopToBottom.firstOrNull()
                                                if (chosen != null) onSelectModel(chosen.id)
                                                state.dismiss()
                                            } else {
                                                expandedRowIndex = idx
                                            }
                                        }
                                        .padding(horizontal = 10.dp, vertical = 9.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Text(
                                        text = if (row.providerKind == "orchestrator") "Orchestrator" else row.title,
                                        fontSize = 13.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = colors.textPrimary,
                                        maxLines = 1
                                    )
                                    if (!effortText.isNullOrBlank()) {
                                        Text(
                                            text = effortText,
                                            fontSize = 13.sp,
                                            color = colors.textMuted,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f, fill = false)
                                        )
                                    }
                                    Spacer(modifier = Modifier.weight(1f))
                                    if (pct != null) {
                                        Text(
                                            text = "${pct.roundToInt()}%",
                                            fontSize = 11.sp,
                                            fontWeight = if (pct <= 20.0) FontWeight.SemiBold else FontWeight.Normal,
                                            color = if (pct <= 20.0) colors.accentRed else colors.textMuted
                                        )
                                    }
                                    if (isActive) {
                                        Icon(
                                            imageVector = Icons.Default.Check,
                                            contentDescription = null,
                                            tint = colors.textPrimary,
                                            modifier = Modifier.size(15.dp)
                                        )
                                    }
                                    if (row.hasSubmenu) {
                                        Icon(
                                            imageVector = Icons.Default.KeyboardArrowDown,
                                            contentDescription = null,
                                            tint = if (isExpanded) colors.textPrimary else colors.textMuted,
                                            modifier = Modifier
                                                .size(16.dp)
                                                .graphicsLayer(rotationZ = if (isExpanded) 180f else 0f)
                                        )
                                    }
                                }

                                if (isExpanded) {
                                    Column(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .padding(horizontal = 2.dp, vertical = 2.dp)
                                            .clip(onyxRadius.cardShape)
                                            .background(mutedBg)
                                            .padding(8.dp),
                                        verticalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        Text(
                                            text = "思考程度".loc,
                                            fontSize = 12.sp,
                                            color = colors.textMuted
                                        )
                                        Row(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .clip(onyxRadius.fieldShape)
                                                .background(colors.surface)
                                                .border(1.dp, colors.border, onyxRadius.fieldShape)
                                                .padding(3.dp),
                                            horizontalArrangement = Arrangement.spacedBy(3.dp)
                                        ) {
                                            row.variantsTopToBottom.forEach { variant ->
                                                val selected = variant.id == state.activeModelId
                                                val lbl = if (row.usesEffortLabels) effortCompactSegmentText(variant) else variant.label
                                                Box(
                                                    modifier = Modifier
                                                        .weight(1f)
                                                        .height(30.dp)
                                                        .clip(onyxRadius.insetFieldShape(3.dp))
                                                        .background(if (selected) actionBg else Color.Transparent)
                                                        .clickable {
                                                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                                            onSelectModel(variant.id)
                                                            state.dismiss()
                                                        },
                                                    contentAlignment = Alignment.Center
                                                ) {
                                                    Text(
                                                        text = lbl,
                                                        fontSize = 12.sp,
                                                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                                        color = if (selected) actionFg else colors.textSecondary,
                                                        maxLines = 1,
                                                        softWrap = false,
                                                        overflow = TextOverflow.Clip
                                                    )
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }

                    if (onOpenQuota != null) {
                        HorizontalDivider(
                            modifier = Modifier.padding(horizontal = 4.dp, vertical = 5.dp),
                            color = colors.border
                        )
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(onyxRadius.fieldShape)
                                .clickable {
                                    haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                    state.dismiss()
                                    onOpenQuota()
                                }
                                .padding(horizontal = 10.dp, vertical = 9.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Speed,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(16.dp)
                            )
                            Text(
                                text = "查看额度使用".loc,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textPrimary,
                                modifier = Modifier.weight(1f)
                            )
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                contentDescription = null,
                                tint = colors.textMuted,
                                modifier = Modifier.size(16.dp)
                            )
                        }
                    }
                }
            }
        }
    }
}

private fun effortFullText(variant: ModelVariant): String {
    return when (variant.effortRank?.rank) {
        0 -> "Low"
        1 -> "Medium"
        2 -> "High"
        3 -> "Extra High"
        else -> variant.label
    }
}

private fun effortCompactSegmentText(variant: ModelVariant): String {
    return when (variant.effortRank?.rank) {
        0 -> "低".loc
        1 -> "中".loc
        2 -> "高".loc
        3 -> "Extra High"
        else -> variant.label
    }
}
