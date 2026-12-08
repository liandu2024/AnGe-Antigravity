package com.antigravity.mobile.ui.components

import android.provider.Settings
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonColors
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.SwitchColors
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextFieldColors
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.DpOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.PopupProperties
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.OnyxType
import com.antigravity.mobile.ui.util.loc

private val OnyxRunningBlueLight = Color(0xFF2563EB)
private val OnyxRunningBlueDark = Color(0xFF60A5FA)

@Composable
fun onyxRunningBlueColor(): Color {
    return if (AntigravityTheme.colors.isDark) OnyxRunningBlueDark else OnyxRunningBlueLight
}

@Composable
private fun isReducedMotionEnabled(): Boolean {
    if (LocalInspectionMode.current) return true
    val context = LocalContext.current
    return remember(context) {
        runCatching {
            Settings.Global.getFloat(
                context.contentResolver,
                Settings.Global.ANIMATOR_DURATION_SCALE,
                1f
            ) == 0f
        }.getOrDefault(false)
    }
}

/**
 * Dual-layer animated blue indicator for active running tasks:
 * - Solid 6dp center core (#2563EB light / #60A5FA dark)
 * - Outer concentric scale+fade-out ripple (1800ms ease-out infinite)
 */
@Composable
fun OnyxRunningBlueDot(
    modifier: Modifier = Modifier,
    coreDiameter: Dp = 6.dp,
    canvasSize: Dp = 14.dp
) {
    val activeBlue = onyxRunningBlueColor()
    val isDark = AntigravityTheme.colors.isDark
    val reducedMotion = isReducedMotionEnabled()

    val rippleProgress = if (reducedMotion) {
        0.35f
    } else {
        val transition = rememberInfiniteTransition(label = "onyxRunningBlueDot")
        val progress by transition.animateFloat(
            initialValue = 0f,
            targetValue = 1f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 1800, easing = LinearOutSlowInEasing),
                repeatMode = RepeatMode.Restart
            ),
            label = "onyxRunningBlueDotRipple"
        )
        progress
    }

    Canvas(modifier = modifier.size(canvasSize)) {
        val coreRadiusPx = (coreDiameter / 2f).toPx()
        val maxRippleRadiusPx = (size.minDimension / 2f).coerceAtLeast(coreRadiusPx)
        val rippleRadiusPx = if (reducedMotion) {
            coreRadiusPx + (maxRippleRadiusPx - coreRadiusPx) * 0.45f
        } else {
            coreRadiusPx + (maxRippleRadiusPx - coreRadiusPx) * rippleProgress
        }
        val baseRippleAlpha = if (isDark) 0.52f else 0.42f
        val rippleAlpha = if (reducedMotion) {
            baseRippleAlpha * 0.45f
        } else {
            baseRippleAlpha * (1f - rippleProgress)
        }

        if (rippleAlpha > 0.01f) {
            drawCircle(
                color = activeBlue.copy(alpha = rippleAlpha),
                radius = rippleRadiusPx
            )
        }
        drawCircle(
            color = activeBlue,
            radius = coreRadiusPx
        )
    }
}

/**
 * Project folder icon for the Projects tab:
 * - Idle: restrained neutral gray outline icon
 * - Running (any active task under this project, even when collapsed or beyond preview truncation):
 *   blue tint (#2563EB light / #60A5FA dark) + gentle 2000ms breathing alpha and subtle radial glow
 */
@Composable
fun OnyxProjectFolderIcon(
    isRunning: Boolean,
    modifier: Modifier = Modifier,
    isPureChat: Boolean = false,
    iconSize: Dp = 15.dp
) {
    val colors = AntigravityTheme.colors
    val iconVector = if (isPureChat) Icons.Outlined.ChatBubbleOutline else Icons.Outlined.Folder

    if (!isRunning) {
        Box(
            modifier = modifier.size(iconSize + 4.dp),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = iconVector,
                contentDescription = null,
                tint = colors.textSecondary,
                modifier = Modifier.size(iconSize)
            )
        }
        return
    }

    val activeBlue = onyxRunningBlueColor()
    val reducedMotion = isReducedMotionEnabled()

    val pulse = if (reducedMotion) {
        0.5f
    } else {
        val transition = rememberInfiniteTransition(label = "onyxProjectFolderPulse")
        val value by transition.animateFloat(
            initialValue = 0f,
            targetValue = 1f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 2000, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "onyxProjectFolderBreath"
        )
        value
    }

    val iconAlpha = 0.74f + 0.26f * pulse
    val glowAlpha = if (colors.isDark) {
        0.12f + 0.16f * pulse
    } else {
        0.08f + 0.14f * pulse
    }
    val glowScale = 0.92f + 0.16f * pulse

    Box(
        modifier = modifier
            .size(iconSize + 4.dp)
            .drawBehind {
                val glowRadius = (size.maxDimension * 0.68f) * glowScale
                drawCircle(
                    brush = Brush.radialGradient(
                        colors = listOf(
                            activeBlue.copy(alpha = glowAlpha),
                            activeBlue.copy(alpha = glowAlpha * 0.35f),
                            Color.Transparent
                        ),
                        radius = glowRadius
                    ),
                    radius = glowRadius
                )
            },
        contentAlignment = Alignment.Center
    ) {
        Icon(
            imageVector = iconVector,
            contentDescription = null,
            tint = activeBlue,
            modifier = Modifier
                .size(iconSize)
                .graphicsLayer { alpha = iconAlpha }
        )
    }
}

/**
 * Unified Onyx DropdownMenu with dynamic [LocalOnyxRadius] card corners,
 * solid Onyx surface, hairline border, and zero Material tonal tint wash.
 */
@Composable
fun OnyxDropdownMenu(
    expanded: Boolean,
    onDismissRequest: () -> Unit,
    modifier: Modifier = Modifier,
    offset: DpOffset = DpOffset(0.dp, 4.dp),
    properties: PopupProperties = PopupProperties(focusable = true),
    content: @Composable ColumnScope.() -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    DropdownMenu(
        expanded = expanded,
        onDismissRequest = onDismissRequest,
        modifier = modifier,
        offset = offset,
        properties = properties,
        shape = onyxRadius.cardShape,
        containerColor = colors.surface,
        tonalElevation = 0.dp,
        shadowElevation = 6.dp,
        border = BorderStroke(0.8.dp, colors.border),
        content = content
    )
}

/** Unified Onyx Switch colors (eliminating default M3 tinted track/outline look). */
@Composable
fun onyxSwitchColors(): SwitchColors {
    val colors = AntigravityTheme.colors
    val checkedThumb = if (colors.isDark) Color(0xFF0A0A0C) else Color.White
    val uncheckedTrack = if (colors.isDark) Color(0xFF2A2F3D) else Color(0xFFD4D4D8)
    val uncheckedThumb = if (colors.isDark) Color(0xFFD4D4D8) else Color.White
    return SwitchDefaults.colors(
        checkedThumbColor = checkedThumb,
        checkedTrackColor = colors.accentIndigo,
        checkedBorderColor = Color.Transparent,
        uncheckedThumbColor = uncheckedThumb,
        uncheckedTrackColor = uncheckedTrack,
        uncheckedBorderColor = colors.border,
        disabledCheckedThumbColor = checkedThumb.copy(alpha = 0.6f),
        disabledCheckedTrackColor = colors.accentIndigo.copy(alpha = 0.35f),
        disabledCheckedBorderColor = Color.Transparent,
        disabledUncheckedThumbColor = colors.textMuted.copy(alpha = 0.45f),
        disabledUncheckedTrackColor = colors.surfaceVariant,
        disabledUncheckedBorderColor = colors.border.copy(alpha = 0.5f)
    )
}

/** Unified Onyx Checkbox respecting [LocalOnyxRadius] and Onyx neutral/accent palette. */
@Composable
fun OnyxCheckbox(
    checked: Boolean,
    onCheckedChange: ((Boolean) -> Unit)?,
    modifier: Modifier = Modifier,
    enabled: Boolean = true
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val boxShape = onyxRadius.proportionalShape(size = 18.dp, ratio = 0.28f)
    val checkTint = if (colors.isDark) Color(0xFF0A0A0C) else Color.White
    val bgColor = when {
        checked && enabled -> colors.accentIndigo
        checked -> colors.accentIndigo.copy(alpha = 0.4f)
        else -> colors.surface
    }
    val borderColor = when {
        checked -> Color.Transparent
        enabled -> colors.textMuted.copy(alpha = 0.55f)
        else -> colors.border
    }

    Box(
        modifier = modifier
            .size(36.dp)
            .clip(onyxRadius.microShape)
            .then(
                if (onCheckedChange != null) {
                    Modifier.clickable(
                        enabled = enabled,
                        role = Role.Checkbox,
                        onClick = { onCheckedChange(!checked) }
                    )
                } else {
                    Modifier
                }
            ),
        contentAlignment = Alignment.Center
    ) {
        Box(
            modifier = Modifier
                .size(18.dp)
                .clip(boxShape)
                .background(bgColor)
                .border(1.2.dp, borderColor, boxShape),
            contentAlignment = Alignment.Center
        ) {
            if (checked) {
                Icon(
                    imageVector = Icons.Default.Check,
                    contentDescription = null,
                    tint = checkTint,
                    modifier = Modifier.size(13.dp)
                )
            }
        }
    }
}

/** Unified Onyx OutlinedTextField colors matching surface/border/ink tokens. */
@Composable
fun onyxOutlinedTextFieldColors(
    containerColor: Color = AntigravityTheme.colors.surface
): TextFieldColors {
    val colors = AntigravityTheme.colors
    return OutlinedTextFieldDefaults.colors(
        focusedContainerColor = containerColor,
        unfocusedContainerColor = containerColor,
        disabledContainerColor = colors.surfaceVariant.copy(alpha = 0.6f),
        focusedBorderColor = colors.accentIndigo,
        unfocusedBorderColor = colors.border,
        disabledBorderColor = colors.border.copy(alpha = 0.5f),
        focusedTextColor = colors.textPrimary,
        unfocusedTextColor = colors.textPrimary,
        disabledTextColor = colors.textMuted,
        focusedLabelColor = colors.textPrimary,
        unfocusedLabelColor = colors.textSecondary,
        focusedPlaceholderColor = colors.textMuted,
        unfocusedPlaceholderColor = colors.textMuted,
        cursorColor = colors.accentIndigo
    )
}

@Composable
fun onyxPrimaryButtonColors(): ButtonColors {
    val colors = AntigravityTheme.colors
    val fg = colors.onAccent
    return ButtonDefaults.buttonColors(
        containerColor = colors.accentIndigo,
        contentColor = fg,
        disabledContainerColor = colors.accentIndigo.copy(alpha = 0.35f),
        disabledContentColor = fg.copy(alpha = 0.65f)
    )
}

@Composable
fun onyxDangerButtonColors(): ButtonColors {
    val colors = AntigravityTheme.colors
    return ButtonDefaults.buttonColors(
        containerColor = colors.accentRed,
        contentColor = Color.White,
        disabledContainerColor = colors.accentRed.copy(alpha = 0.35f),
        disabledContentColor = Color.White.copy(alpha = 0.65f)
    )
}

// ============================================================================
// Onyx v2 Shared Secondary-Surface Primitives
// (Unified across Light Alabaster & Dark Onyx modes)
// ============================================================================

/**
 * 统一 Onyx v2 Sheet 顶栏：
 * 左对齐主标题 + 可选副标题（支持文件路径 monospace）+ 可选前置控件 + 右侧自定义图标动作 + 微描边「完成」按钮（跟随全局圆角）。
 */
@Composable
fun OnyxSheetHeader(
    title: String,
    modifier: Modifier = Modifier,
    subtitle: String? = null,
    subtitleMonospace: Boolean = false,
    titleBadge: (@Composable () -> Unit)? = null,
    leadingAction: (@Composable () -> Unit)? = null,
    trailingActions: (@Composable RowScope.() -> Unit)? = null,
    doneLabel: String = "完成".loc,
    onDone: (() -> Unit)? = null,
    showBottomDivider: Boolean = false,
    horizontalPadding: Dp = 16.dp
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    Column(modifier = modifier.fillMaxWidth()) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = horizontalPadding)
                .padding(top = 2.dp, bottom = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            if (leadingAction != null) {
                leadingAction()
            }
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = title,
                        fontSize = 18.sp,
                        lineHeight = 24.sp,
                        fontWeight = FontWeight.Bold,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    if (titleBadge != null) {
                        titleBadge()
                    }
                }
                if (!subtitle.isNullOrBlank()) {
                    Text(
                        text = subtitle,
                        fontSize = 12.sp,
                        lineHeight = 16.sp,
                        fontFamily = if (subtitleMonospace) FontFamily.Monospace else FontFamily.Default,
                        color = colors.textMuted,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                if (trailingActions != null) {
                    trailingActions()
                }
                if (onDone != null) {
                    Surface(
                        onClick = onDone,
                        shape = onyxRadius.fieldShape,
                        color = colors.surface,
                        border = BorderStroke(0.8.dp, colors.border),
                        tonalElevation = 0.dp
                    ) {
                        Text(
                            text = doneLabel,
                            fontSize = 13.sp,
                            lineHeight = 18.sp,
                            fontWeight = FontWeight.Medium,
                            color = colors.textPrimary,
                            maxLines = 1,
                            softWrap = false,
                            modifier = Modifier.padding(horizontal = 14.dp, vertical = 6.dp)
                        )
                    }
                }
            }
        }
        if (showBottomDivider) {
            OnyxHairlineDivider()
        }
    }
}

/** 单一纯白 / 深 Onyx 细边框分组容器（0.7dp hairline，0 厚重阴影）。 */
@Composable
fun OnyxGroupedCard(
    modifier: Modifier = Modifier,
    shape: Shape = LocalOnyxRadius.current.cardShape,
    containerColor: Color = AntigravityTheme.colors.surface,
    borderColor: Color = AntigravityTheme.colors.border,
    borderWidth: Dp = 0.7.dp,
    contentPadding: PaddingValues = PaddingValues(0.dp),
    content: @Composable ColumnScope.() -> Unit
) {
    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(shape)
            .background(containerColor)
            .border(borderWidth, borderColor, shape)
            .padding(contentPadding),
        content = content
    )
}

/** 统一行间细分隔线（0.5dp hairline）。 */
@Composable
fun OnyxHairlineDivider(
    modifier: Modifier = Modifier,
    startIndent: Dp = 0.dp
) {
    val colors = AntigravityTheme.colors
    HorizontalDivider(
        modifier = modifier.padding(start = startIndent),
        thickness = 0.5.dp,
        color = colors.separator.copy(alpha = if (colors.isDark) 0.55f else 0.45f)
    )
}

/** 分区标题行：左侧克制标题（支持可选计数），右侧内联动作插槽。 */
@Composable
fun OnyxSectionHeader(
    title: String,
    modifier: Modifier = Modifier,
    trailing: (@Composable RowScope.() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Text(
            text = title,
            fontSize = 12.sp,
            lineHeight = 16.sp,
            fontWeight = FontWeight.Medium,
            style = OnyxType.tabular,
            color = colors.textMuted,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
        )
        if (trailing != null) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                content = trailing
            )
        }
    }
}

/** 黑白反色 / 极细框单色微标（如 ULTRA / PRO / 未配对 / 可选 / M / A / D）。统一跟随全局 [OnyxCornerRadius.microShape]。 */
@Suppress("UNUSED_PARAMETER")
@Composable
fun OnyxMonochromeBadge(
    text: String,
    modifier: Modifier = Modifier,
    inverted: Boolean = false,
    pill: Boolean = false,
    monospace: Boolean = false,
    accentColor: Color? = null
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val shape = onyxRadius.microShape
    val bg = when {
        inverted -> colors.accentIndigo
        accentColor != null -> accentColor.copy(alpha = if (colors.isDark) 0.14f else 0.10f)
        else -> colors.surfaceVariant
    }
    val fg = when {
        inverted -> colors.onAccent
        accentColor != null -> accentColor
        else -> colors.textSecondary
    }
    val borderColor = when {
        inverted -> Color.Transparent
        accentColor != null -> accentColor.copy(alpha = 0.28f)
        else -> colors.border
    }

    Box(
        modifier = modifier
            .clip(shape)
            .background(bg)
            .then(
                if (borderColor != Color.Transparent) {
                    Modifier.border(0.6.dp, borderColor, shape)
                } else {
                    Modifier
                }
            )
            .padding(horizontal = 7.dp, vertical = 2.dp),
        contentAlignment = Alignment.Center
    ) {
        Text(
            text = text,
            fontSize = 11.sp,
            lineHeight = 14.sp,
            fontWeight = if (inverted) FontWeight.Bold else FontWeight.Medium,
            fontFamily = if (monospace) FontFamily.Monospace else FontFamily.Default,
            style = if (monospace) OnyxType.monoXs else OnyxType.tabular,
            color = fg,
            maxLines = 1,
            softWrap = false
        )
    }
}

/** 微描边次按钮：纯白/深 Onyx 表面 + hairline 边框 + 单线图标 + 清晰文字。统一跟随全局 [OnyxCornerRadius.fieldShape]。 */
@Suppress("UNUSED_PARAMETER")
@Composable
fun OnyxOutlineActionButton(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    icon: ImageVector? = null,
    enabled: Boolean = true,
    isLoading: Boolean = false,
    pill: Boolean = false,
    compact: Boolean = false,
    contentColor: Color? = null
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val shape = onyxRadius.fieldShape
    val fg = contentColor ?: if (enabled) colors.textPrimary else colors.textMuted
    val horizontalPad = if (compact) 10.dp else 14.dp
    val verticalPad = if (compact) 6.dp else 9.dp
    val fontSize = if (compact) 12.sp else 13.sp
    val iconSize = if (compact) 14.dp else 16.dp

    Surface(
        onClick = onClick,
        enabled = enabled && !isLoading,
        shape = shape,
        color = colors.surface,
        border = BorderStroke(0.8.dp, if (enabled) colors.border else colors.border.copy(alpha = 0.5f)),
        tonalElevation = 0.dp,
        modifier = modifier.heightIn(min = if (compact) 32.dp else 40.dp)
    ) {
        Row(
            modifier = Modifier.padding(horizontal = horizontalPad, vertical = verticalPad),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp, Alignment.CenterHorizontally)
        ) {
            if (isLoading) {
                CircularProgressIndicator(
                    modifier = Modifier.size(iconSize),
                    strokeWidth = 1.6.dp,
                    color = fg
                )
            } else if (icon != null) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    tint = fg,
                    modifier = Modifier.size(iconSize)
                )
            }
            Text(
                text = label,
                fontSize = fontSize,
                lineHeight = if (compact) 16.sp else 18.sp,
                fontWeight = FontWeight.Medium,
                color = fg,
                maxLines = 1,
                softWrap = false,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

/** 微描边纯图标按钮（用于 Sheet 顶栏扫码/复制/新建文件夹/隐私切换等紧凑操作）。 */
@Composable
fun OnyxOutlineIconButton(
    icon: ImageVector,
    contentDescription: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    isLoading: Boolean = false,
    active: Boolean = false,
    size: Dp = 34.dp,
    iconSize: Dp = 17.dp,
    pill: Boolean = false
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val shape = if (pill && onyxRadius.clamped > 0) CircleShape else onyxRadius.fieldShape
    val tint = when {
        !enabled -> colors.textMuted
        active -> colors.accentIndigo
        else -> colors.textPrimary
    }

    Surface(
        onClick = onClick,
        enabled = enabled && !isLoading,
        shape = shape,
        color = colors.surface,
        border = BorderStroke(
            width = if (active) 1.dp else 0.8.dp,
            color = if (active) colors.accentIndigo.copy(alpha = 0.55f) else colors.border
        ),
        tonalElevation = 0.dp,
        modifier = modifier.size(size)
    ) {
        Box(contentAlignment = Alignment.Center) {
            if (isLoading) {
                CircularProgressIndicator(
                    modifier = Modifier.size(iconSize),
                    strokeWidth = 1.7.dp,
                    color = tint
                )
            } else {
                Icon(
                    imageVector = icon,
                    contentDescription = contentDescription,
                    tint = tint,
                    modifier = Modifier.size(iconSize)
                )
            }
        }
    }
}

/** 实黑（深色实白）高对比主动作按钮：强制采用 [onyxPrimaryButtonColors] 避免白底白字。 */
@Composable
fun OnyxPrimaryActionButton(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    icon: ImageVector? = null,
    enabled: Boolean = true,
    isLoading: Boolean = false,
    height: Dp = 44.dp
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    Button(
        onClick = onClick,
        enabled = enabled && !isLoading,
        shape = onyxRadius.fieldShape,
        colors = onyxPrimaryButtonColors(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 10.dp),
        modifier = modifier.defaultMinSize(minHeight = height)
    ) {
        if (isLoading) {
            CircularProgressIndicator(
                modifier = Modifier.size(16.dp),
                strokeWidth = 2.dp,
                color = colors.onAccent
            )
            Spacer(modifier = Modifier.width(8.dp))
        } else if (icon != null) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                tint = colors.onAccent,
                modifier = Modifier.size(17.dp)
            )
            Spacer(modifier = Modifier.width(7.dp))
        }
        Text(
            text = label,
            fontSize = 14.sp,
            lineHeight = 20.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            softWrap = false,
            overflow = TextOverflow.Ellipsis
        )
    }
}

/** 高对比分段控制器：浅灰轨道 + 纯白/深 Onyx 选中滑块 + 细描边。 */
@Composable
fun OnyxSegmentedControl(
    labels: List<String>,
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val innerShape = onyxRadius.insetFieldShape(3.dp)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(onyxRadius.fieldShape)
            .background(colors.tertiaryBackground)
            .border(0.5.dp, colors.border.copy(alpha = 0.7f), onyxRadius.fieldShape)
            .padding(3.dp),
        horizontalArrangement = Arrangement.spacedBy(3.dp)
    ) {
        labels.forEachIndexed { idx, label ->
            val selected = idx == selectedIndex
            Box(
                modifier = Modifier
                    .weight(1f)
                    .clip(innerShape)
                    .background(if (selected) colors.surface else Color.Transparent)
                    .then(
                        if (selected) {
                            Modifier.border(0.6.dp, colors.border, innerShape)
                        } else {
                            Modifier
                        }
                    )
                    .clickable { onSelect(idx) }
                    .padding(horizontal = 6.dp, vertical = 7.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = label,
                    fontSize = 13.sp,
                    lineHeight = 18.sp,
                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                    style = OnyxType.tabular,
                    color = if (selected) colors.textPrimary else colors.textSecondary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
    }
}

/**
 * 线性旋转 chevron 折叠行（彻底替代原生黑色三角 ▼/▲）：
 * 点击平滑旋转右侧 chevron（0° → 90°）并展开/收起内部区域。
 */
@Composable
fun OnyxDisclosureRow(
    title: String,
    expanded: Boolean,
    onToggle: () -> Unit,
    modifier: Modifier = Modifier,
    leadingIcon: ImageVector? = null,
    subtitle: String? = null,
    trailingSummary: String? = null,
    titleBadge: (@Composable () -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit
) {
    val colors = AntigravityTheme.colors
    val chevronRotation by animateFloatAsState(
        targetValue = if (expanded) 90f else 0f,
        animationSpec = tween(durationMillis = 180, easing = FastOutSlowInEasing),
        label = "onyxDisclosureChevron"
    )

    Column(modifier = modifier.fillMaxWidth()) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(onClick = onToggle)
                .padding(horizontal = 14.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            if (leadingIcon != null) {
                Icon(
                    imageVector = leadingIcon,
                    contentDescription = null,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(18.dp)
                )
            }
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = title,
                        fontSize = 14.sp,
                        lineHeight = 20.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    if (titleBadge != null) {
                        titleBadge()
                    }
                }
                if (!subtitle.isNullOrBlank()) {
                    Text(
                        text = subtitle,
                        fontSize = 12.sp,
                        lineHeight = 16.sp,
                        color = colors.textMuted,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
            if (!trailingSummary.isNullOrBlank()) {
                Text(
                    text = trailingSummary,
                    fontSize = 12.sp,
                    color = colors.textMuted,
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis
                )
            }
            Icon(
                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier
                    .size(18.dp)
                    .rotate(chevronRotation)
            )
        }
        AnimatedVisibility(
            visible = expanded,
            enter = fadeIn(tween(150)) + expandVertically(tween(200)),
            exit = fadeOut(tween(120)) + shrinkVertically(tween(180))
        ) {
            Column(modifier = Modifier.fillMaxWidth()) {
                OnyxHairlineDivider()
                content()
            }
        }
    }
}

/** 单色微描边切换胶囊（替代 Material3 默认淡紫 FilterChip）。 */
@Composable
fun OnyxTogglePill(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    Surface(
        onClick = onClick,
        shape = onyxRadius.fieldShape,
        color = if (selected) colors.accentIndigo else colors.surface,
        border = BorderStroke(
            width = 0.8.dp,
            color = if (selected) Color.Transparent else colors.border
        ),
        tonalElevation = 0.dp,
        modifier = modifier
    ) {
        Text(
            text = label,
            fontSize = 12.sp,
            lineHeight = 16.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            color = if (selected) colors.onAccent else colors.textSecondary,
            maxLines = 1,
            softWrap = false,
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp)
        )
    }
}
