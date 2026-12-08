package com.antigravity.mobile.ui.theme

import android.app.Activity
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.core.view.WindowCompat
import kotlin.math.roundToInt

/**
 * Open-Box aligned three-tier global corner radius system for AnGe-Gravity.
 *
 * Derives concentric field / card / panel / micro corner radii from a single user-adjustable
 * [base] value in `0..32` (default `18`, presets: Compact `12`, Standard `18`, Large `24`).
 */
@Immutable
data class OnyxCornerRadius(val base: Int = DEFAULT_BASE) {
    val clamped: Int = base.coerceIn(MIN_BASE, MAX_BASE)
    val field: Dp = if (clamped == 0) 0.dp else clamped.dp
    val card: Dp = if (clamped == 0) 0.dp else (clamped + 1).dp
    val panel: Dp = if (clamped == 0) 0.dp else (clamped + 3).dp
    val micro: Dp = if (clamped == 0) 0.dp else (clamped * 0.45f).roundToInt().coerceIn(4, 8).dp

    val fieldShape: RoundedCornerShape = RoundedCornerShape(field)
    val cardShape: RoundedCornerShape = RoundedCornerShape(card)
    val panelShape: RoundedCornerShape = RoundedCornerShape(panel)
    val microShape: RoundedCornerShape = RoundedCornerShape(micro)
    val miniShape: RoundedCornerShape = RoundedCornerShape(
        if (clamped == 0) 0.dp else (micro * 0.35f).coerceIn(1.5.dp, 3.dp)
    )
    val panelTopShape: RoundedCornerShape = RoundedCornerShape(topStart = panel, topEnd = panel)
    val panelBottomShape: RoundedCornerShape = RoundedCornerShape(bottomStart = panel, bottomEnd = panel)
    val cardTopShape: RoundedCornerShape = RoundedCornerShape(topStart = card, topEnd = card)
    val cardBottomShape: RoundedCornerShape = RoundedCornerShape(bottomStart = card, bottomEnd = card)
    val microTopShape: RoundedCornerShape = RoundedCornerShape(topStart = micro, topEnd = micro)
    val chartBarShape: RoundedCornerShape = RoundedCornerShape(
        topStart = if (clamped == 0) 0.dp else (micro * 0.5f).coerceIn(2.dp, 4.dp),
        topEnd = if (clamped == 0) 0.dp else (micro * 0.5f).coerceIn(2.dp, 4.dp),
        bottomStart = if (clamped == 0) 0.dp else (micro * 0.2f).coerceIn(1.dp, 2.dp),
        bottomEnd = if (clamped == 0) 0.dp else (micro * 0.2f).coerceIn(1.dp, 2.dp)
    )

    /** Concentric inner corner shape for controls nested inside a [fieldShape] container. */
    fun insetFieldShape(inset: Dp = 3.dp): RoundedCornerShape =
        RoundedCornerShape(if (clamped == 0) 0.dp else (field - inset).coerceAtLeast(0.dp))

    /** Proportional corner shape for square icons/avatars that still flattens to 0dp when base=0. */
    fun proportionalShape(size: Dp, ratio: Float = 0.24f): RoundedCornerShape =
        RoundedCornerShape(
            if (clamped == 0) 0.dp
            else (size * ratio * (clamped.toFloat() / DEFAULT_BASE.toFloat())).coerceAtMost(size * 0.5f)
        )

    companion object {
        const val DEFAULT_BASE = 18
        const val MIN_BASE = 0
        const val MAX_BASE = 32
        const val PRESET_COMPACT = 12
        const val PRESET_STANDARD = 18
        const val PRESET_LARGE = 24
    }
}

val LocalAppColors = staticCompositionLocalOf<AppColors> {
    error("No AppColors provided")
}

val LocalOnyxRadius = staticCompositionLocalOf { OnyxCornerRadius(OnyxCornerRadius.DEFAULT_BASE) }

object AntigravityTheme {
    val colors: AppColors
        @Composable
        @ReadOnlyComposable
        get() = LocalAppColors.current

    val radius: OnyxCornerRadius
        @Composable
        @ReadOnlyComposable
        get() = LocalOnyxRadius.current
}

private val LightMaterialColorScheme = lightColorScheme(
    primary = LightAppleIndigo,
    onPrimary = Color.White,
    secondary = LightAppleGreen,
    error = LightAppleRed,
    background = LightSystemGroupedBackground,
    onBackground = LightLabel,
    surface = LightSecondarySystemGroupedBackground,
    onSurface = LightLabel,
    surfaceVariant = LightSecondarySystemBackground,
    onSurfaceVariant = LightSecondaryLabel,
    surfaceContainer = LightSecondarySystemGroupedBackground,
    surfaceContainerLow = LightSystemGroupedBackground,
    surfaceContainerHigh = LightSecondarySystemGroupedBackground,
    outline = LightBorder
)

private val DarkMaterialColorScheme = darkColorScheme(
    primary = DarkAppleIndigo,
    onPrimary = Color(0xFF0A0A0C),
    secondary = DarkAppleGreen,
    error = DarkAppleRed,
    background = DarkSystemGroupedBackground,
    onBackground = DarkLabel,
    surface = DarkSecondarySystemGroupedBackground,
    onSurface = DarkLabel,
    surfaceVariant = DarkSecondarySystemBackground,
    onSurfaceVariant = DarkSecondaryLabel,
    surfaceContainer = DarkSecondarySystemBackground,
    surfaceContainerLow = DarkSecondarySystemGroupedBackground,
    surfaceContainerHigh = DarkSecondarySystemBackground,
    outline = DarkBorder
)

private val NordMaterialColorScheme = darkColorScheme(
    primary = NordFrostAccent,
    onPrimary = NordBackground,
    secondary = Color(0xFFA3BE8C),
    error = Color(0xFFBF616A),
    background = NordBackground,
    onBackground = NordForeground,
    surface = NordSurface,
    onSurface = NordForeground,
    surfaceVariant = NordSurfaceVariant,
    onSurfaceVariant = NordSecondaryForeground,
    surfaceContainer = NordSurfaceVariant,
    surfaceContainerLow = NordBackground,
    surfaceContainerHigh = NordSurface,
    outline = NordBorder
)

private fun buildMaterialScheme(appColors: AppColors): androidx.compose.material3.ColorScheme {
    return if (appColors.isDark) {
        darkColorScheme(
            primary = appColors.accentIndigo,
            onPrimary = appColors.userBubbleText,
            secondary = appColors.accentGreen,
            error = appColors.accentRed,
            background = appColors.background,
            onBackground = appColors.textPrimary,
            surface = appColors.surface,
            onSurface = appColors.textPrimary,
            surfaceVariant = appColors.surfaceVariant,
            onSurfaceVariant = appColors.textSecondary,
            surfaceContainer = appColors.surfaceVariant,
            surfaceContainerLow = appColors.background,
            surfaceContainerHigh = appColors.surface,
            outline = appColors.border
        )
    } else {
        lightColorScheme(
            primary = appColors.accentIndigo,
            onPrimary = appColors.userBubbleText,
            secondary = appColors.accentGreen,
            error = appColors.accentRed,
            background = appColors.background,
            onBackground = appColors.textPrimary,
            surface = appColors.surface,
            onSurface = appColors.textPrimary,
            surfaceVariant = appColors.surfaceVariant,
            onSurfaceVariant = appColors.textSecondary,
            surfaceContainer = appColors.surface,
            surfaceContainerLow = appColors.background,
            surfaceContainerHigh = appColors.surface,
            outline = appColors.border
        )
    }
}

@Composable
fun AntigravityTheme(
    themeMode: String = "system",
    cornerRadius: Int = OnyxCornerRadius.DEFAULT_BASE,
    content: @Composable () -> Unit
) {
    val isSystemDark = isSystemInDarkTheme()
    val isDark = when (themeMode.lowercase()) {
        "light" -> false
        "dark", "nord" -> true
        else -> isSystemDark
    }

    val appColors = if (isDark) DarkAppColors else LightAppColors
    val materialColors = if (isDark) DarkMaterialColorScheme else LightMaterialColorScheme
    val onyxRadius = remember(cornerRadius) { OnyxCornerRadius(cornerRadius) }
    val materialShapes = remember(onyxRadius) {
        Shapes(
            extraSmall = onyxRadius.microShape,
            small = onyxRadius.fieldShape,
            medium = onyxRadius.fieldShape,
            large = onyxRadius.cardShape,
            extraLarge = onyxRadius.panelShape
        )
    }

    val view = LocalView.current
    if (!view.isInEditMode) {
        SideEffect {
            val window = (view.context as? Activity)?.window ?: return@SideEffect
            val insetsController = WindowCompat.getInsetsController(window, view)
            insetsController.isAppearanceLightStatusBars = !isDark
            insetsController.isAppearanceLightNavigationBars = !isDark
        }
    }

    CompositionLocalProvider(
        LocalAppColors provides appColors,
        LocalOnyxRadius provides onyxRadius
    ) {
        MaterialTheme(
            colorScheme = materialColors,
            shapes = materialShapes,
            typography = Typography,
            content = content
        )
    }
}
