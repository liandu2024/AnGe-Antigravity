package com.antigravity.mobile.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.DisableSelection
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.SwarmBrief
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.OnyxType
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlin.math.hypot

/**
 * Antigravity Onyx monochrome three-node collaboration vector icon (zero emoji).
 * Draws a central Y-hub connecting one top node and two bottom nodes as hollow stroked circles.
 */
@Composable
fun SwarmNodesIcon(
    tint: Color,
    modifier: Modifier = Modifier
) {
    Canvas(modifier = modifier) {
        val w = size.width
        val h = size.height
        val strokePx = (minOf(w, h) * 0.095f).coerceAtLeast(1.4.dp.toPx())
        val nodeR = minOf(w, h) * 0.145f
        val hub = Offset(w * 0.50f, h * 0.56f)
        val top = Offset(w * 0.50f, h * 0.21f)
        val left = Offset(w * 0.22f, h * 0.77f)
        val right = Offset(w * 0.78f, h * 0.77f)

        fun drawSpoke(target: Offset) {
            val dx = target.x - hub.x
            val dy = target.y - hub.y
            val dist = hypot(dx, dy).coerceAtLeast(0.001f)
            val endX = target.x - (dx / dist) * nodeR
            val endY = target.y - (dy / dist) * nodeR
            drawLine(
                color = tint,
                start = hub,
                end = Offset(endX, endY),
                strokeWidth = strokePx,
                cap = StrokeCap.Round
            )
        }

        drawSpoke(top)
        drawSpoke(left)
        drawSpoke(right)

        drawCircle(color = tint, radius = strokePx * 0.55f, center = hub)
        val ringStyle = Stroke(width = strokePx)
        drawCircle(color = tint, radius = nodeR, center = top, style = ringStyle)
        drawCircle(color = tint, radius = nodeR, center = left, style = ringStyle)
        drawCircle(color = tint, radius = nodeR, center = right, style = ringStyle)
    }
}

/**
 * Resolves the concise status pill (dot color + label) for a Swarm entry card from [SwarmBrief].
 */
internal data class SwarmEntryPillModel(
    val label: String,
    val isAttention: Boolean = false,
    val isWorking: Boolean = false,
    val isCompleted: Boolean = false
)

internal fun resolveSwarmEntryPill(brief: SwarmBrief?): SwarmEntryPillModel {
    if (brief == null) {
        return SwarmEntryPillModel(label = "蜂群".loc)
    }
    if (!brief.active) {
        return if (brief.totalMembers > 0 || brief.latestSeq > 0) {
            SwarmEntryPillModel(label = "已完成".loc, isCompleted = true)
        } else {
            SwarmEntryPillModel(label = "蜂群".loc)
        }
    }
    if (brief.attentionCount > 0) {
        return SwarmEntryPillModel(
            label = "待处理 · %d".loc(brief.attentionCount),
            isAttention = true
        )
    }
    if (brief.workingCount > 0) {
        val text = if (brief.totalMembers > 0) {
            "进行中 · %1\$d/%2\$d".loc(brief.workingCount, brief.totalMembers)
        } else {
            "进行中".loc
        }
        return SwarmEntryPillModel(label = text, isWorking = true)
    }
    val lowerPhase = brief.phase.trim().lowercase()
    val looksDone = lowerPhase.contains("done") ||
        lowerPhase.contains("complete") ||
        lowerPhase.contains("finish") ||
        brief.phase.contains("完成")
    if (looksDone) {
        val text = if (brief.totalMembers > 0) {
            "已完成 · %1\$d/%2\$d".loc(brief.totalMembers, brief.totalMembers)
        } else {
            "已完成".loc
        }
        return SwarmEntryPillModel(label = text, isCompleted = true)
    }
    if (brief.totalMembers > 0) {
        return SwarmEntryPillModel(
            label = "规划中 · %d".loc(brief.totalMembers)
        )
    }
    return SwarmEntryPillModel(label = "规划中".loc)
}

/**
 * Antigravity Onyx inline chat card for `sidecar://swarm/swarm_board` links.
 * Matches Stitch `agy-mobile-swarm-entry.png`: monochrome node icon, bold title,
 * live status micro-pill, and right chevron on a single crisp row.
 */
@Composable
fun SwarmEntryLinkCard(
    title: String,
    uri: String,
    swarmBrief: SwarmBrief?,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val haptic = rememberHaptic()
    val isDark = colors.isDark
    val cardBg = if (isDark) Color(0xFF181C26) else Color(0xFFF6F6F7)
    val pillBg = if (isDark) Color(0xFF12151E) else Color(0xFFFFFFFF)
    val displayTitle = title.trim()
        .takeIf { it.isNotEmpty() && !it.startsWith("sidecar://", ignoreCase = true) }
        ?: "Open the Swarm UI"
    val pill = resolveSwarmEntryPill(swarmBrief)
    val dotColor = when {
        pill.isAttention -> colors.accentOrange
        pill.isWorking -> colors.accentBlue
        pill.isCompleted -> colors.accentGreen
        else -> colors.textMuted
    }

    DisableSelection {
        Row(
            modifier = modifier
                .fillMaxWidth()
                .clip(onyxRadius.cardShape)
                .background(cardBg)
                .border(0.8.dp, colors.border, onyxRadius.cardShape)
                .clickable {
                    haptic.light()
                    onClick()
                }
                .padding(horizontal = 14.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                modifier = Modifier.weight(1f),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                SwarmNodesIcon(
                    tint = colors.textPrimary,
                    modifier = Modifier.size(19.dp)
                )

                Text(
                    text = displayTitle,
                    color = colors.textPrimary,
                    fontSize = 14.sp,
                    lineHeight = 20.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )

                Row(
                    modifier = Modifier
                        .clip(onyxRadius.fieldShape)
                        .background(pillBg)
                        .border(0.7.dp, colors.border, onyxRadius.fieldShape)
                        .padding(horizontal = 9.dp, vertical = 3.5.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(6.dp)
                            .clip(CircleShape)
                            .background(dotColor)
                    )
                    Text(
                        text = pill.label,
                        color = colors.textSecondary,
                        fontSize = 11.sp,
                        lineHeight = 16.sp,
                        fontWeight = FontWeight.Medium,
                        style = OnyxType.tabular,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }

            Spacer(modifier = Modifier.width(8.dp))

            Icon(
                imageVector = Icons.Default.ChevronRight,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(18.dp)
            )
        }
    }
}

/**
 * Compact Antigravity Onyx Swarm summary banner (retained for non-markdown contexts).
 */
@Composable
fun SwarmBanner(
    brief: SwarmBrief,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    SwarmEntryLinkCard(
        title = brief.title.ifBlank { "Open the Swarm UI" },
        uri = "sidecar://swarm/swarm_board",
        swarmBrief = brief,
        onClick = onClick,
        modifier = modifier
    )
}
