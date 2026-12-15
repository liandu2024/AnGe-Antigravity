package com.antigravity.mobile.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

object WarmPrecisionColors {
    // Light palette (matches .stitch/DESIGN.md & Desktop PWA)
    val LightBgBase = Color(0xFFFAFAFA)
    val LightBgSurface = Color(0xFFFFFFFF)
    val LightBorder = Color(0xFFE4E4E7)
    val LightTextPrimary = Color(0xFF18181B)
    val LightTextSecondary = Color(0xFF52525B)
    val LightAccentTeal = Color(0xFF0F766E)
    val LightError = Color(0xFFB91C1C)

    // Dark palette
    val DarkBgBase = Color(0xFF0E0F12)
    val DarkBgSurface = Color(0xFF15171C)
    val DarkBorder = Color(0x1FFFFFFF)
    val DarkTextPrimary = Color(0xFFF4F4F5)
    val DarkTextSecondary = Color(0xFFA1A1AA)
    val DarkAccentTeal = Color(0xFF2DD4BF)
    val DarkError = Color(0xFFF87171)
}

private val LightColors = lightColorScheme(
    primary = WarmPrecisionColors.LightTextPrimary,
    onPrimary = Color.White,
    secondary = WarmPrecisionColors.LightAccentTeal,
    onSecondary = Color.White,
    background = WarmPrecisionColors.LightBgBase,
    onBackground = WarmPrecisionColors.LightTextPrimary,
    surface = WarmPrecisionColors.LightBgSurface,
    onSurface = WarmPrecisionColors.LightTextPrimary,
    surfaceVariant = WarmPrecisionColors.LightBgBase,
    onSurfaceVariant = WarmPrecisionColors.LightTextSecondary,
    outline = WarmPrecisionColors.LightBorder,
    error = WarmPrecisionColors.LightError,
    onError = Color.White
)

private val DarkColors = darkColorScheme(
    primary = WarmPrecisionColors.DarkTextPrimary,
    onPrimary = WarmPrecisionColors.LightTextPrimary,
    secondary = WarmPrecisionColors.DarkAccentTeal,
    onSecondary = WarmPrecisionColors.DarkBgBase,
    background = WarmPrecisionColors.DarkBgBase,
    onBackground = WarmPrecisionColors.DarkTextPrimary,
    surface = WarmPrecisionColors.DarkBgSurface,
    onSurface = WarmPrecisionColors.DarkTextPrimary,
    surfaceVariant = WarmPrecisionColors.DarkBgBase,
    onSurfaceVariant = WarmPrecisionColors.DarkTextSecondary,
    outline = WarmPrecisionColors.DarkBorder,
    error = WarmPrecisionColors.DarkError,
    onError = WarmPrecisionColors.DarkBgBase
)

@Composable
fun AnGeGravityTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit
) {
    MaterialTheme(
        colorScheme = if (darkTheme) DarkColors else LightColors,
        content = content
    )
}
