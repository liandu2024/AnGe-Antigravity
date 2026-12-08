package com.antigravity.mobile.ui.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.sp

/**
 * AnGe-Gravity — Antigravity 2.37.0 Onyx Typography Tokens.
 *
 * Strict 8-level integer `.sp` scale (11 / 12 / 13 / 14 / 15 / 16 / 18 / 20)
 * paired with 4 standard weights (Normal / Medium / SemiBold / Bold).
 *
 * - Default UI & display family is [FontFamily.Default] (geometric sans-serif).
 * - Numeric UI indicators (timestamps, percentages, counters) use [FontFamily.Default]
 *   with [TabularFeatureSettings] (`"tnum"`) rather than switching to monospace.
 * - [FontFamily.Monospace] is reserved strictly for code blocks, inline code,
 *   file paths, terminal output, diffs, and technical identifiers.
 */
object OnyxFont {
    val Sans: FontFamily = FontFamily.Default
    val Mono: FontFamily = FontFamily.Monospace

    /** OpenType tabular numerals (`tnum`) for aligned UI numbers without switching to monospace. */
    const val TabularFeatureSettings: String = "tnum"

    // 8-level integer font size scale
    val xs: TextUnit = 11.sp
    val sm: TextUnit = 12.sp
    val compact: TextUnit = 13.sp
    val base: TextUnit = 14.sp
    val md: TextUnit = 15.sp
    val lg: TextUnit = 16.sp
    val xl: TextUnit = 18.sp
    val xxl: TextUnit = 20.sp

    // Matching 8-level integer line height scale
    val xsLineHeight: TextUnit = 16.sp
    val smLineHeight: TextUnit = 16.sp
    val compactLineHeight: TextUnit = 18.sp
    val baseLineHeight: TextUnit = 20.sp
    val mdLineHeight: TextUnit = 22.sp
    val lgLineHeight: TextUnit = 24.sp
    val xlLineHeight: TextUnit = 26.sp
    val xxlLineHeight: TextUnit = 28.sp

    // 4 standard font weights
    val Regular: FontWeight = FontWeight.Normal
    val Medium: FontWeight = FontWeight.Medium
    val SemiBold: FontWeight = FontWeight.SemiBold
    val Bold: FontWeight = FontWeight.Bold
}

/**
 * Semantic Onyx typography styles matching Google Antigravity 2.37.0.
 */
object OnyxTypography {
    /** 11.sp / 16.sp — Status pills, badges, micro counters (maps to Material3 `labelSmall`). */
    val xs = TextStyle(
        fontFamily = OnyxFont.Sans,
        fontWeight = FontWeight.Normal,
        fontSize = OnyxFont.xs,
        lineHeight = OnyxFont.xsLineHeight,
        color = Color.Unspecified
    )

    /** 12.sp / 16.sp — Timestamps, secondary metadata, section headers (maps to `bodySmall` / `labelMedium`). */
    val sm = TextStyle(
        fontFamily = OnyxFont.Sans,
        fontWeight = FontWeight.Normal,
        fontSize = OnyxFont.sm,
        lineHeight = OnyxFont.smLineHeight,
        color = Color.Unspecified
    )

    /** 13.sp / 18.sp — List/conversation row titles, tabs, context bar, menus, tool summaries (maps to `labelLarge`). */
    val compact = TextStyle(
        fontFamily = OnyxFont.Sans,
        fontWeight = FontWeight.Medium,
        fontSize = OnyxFont.compact,
        lineHeight = OnyxFont.compactLineHeight,
        color = Color.Unspecified
    )

    /** 14.sp / 20.sp — UI body, chat standard text, top bar titles, inputs, primary buttons (maps to `bodyMedium` / `titleSmall`). */
    val base = TextStyle(
        fontFamily = OnyxFont.Sans,
        fontWeight = FontWeight.Normal,
        fontSize = OnyxFont.base,
        lineHeight = OnyxFont.baseLineHeight,
        color = Color.Unspecified
    )

    /** 15.sp / 22.sp — Mobile reading stream body, Markdown H4 (maps to `bodyLarge`). */
    val md = TextStyle(
        fontFamily = OnyxFont.Sans,
        fontWeight = FontWeight.Normal,
        fontSize = OnyxFont.md,
        lineHeight = OnyxFont.mdLineHeight,
        color = Color.Unspecified
    )

    /** 16.sp / 24.sp — Sheet/page main titles, Markdown H3 (maps to `titleMedium`). */
    val lg = TextStyle(
        fontFamily = OnyxFont.Sans,
        fontWeight = FontWeight.SemiBold,
        fontSize = OnyxFont.lg,
        lineHeight = OnyxFont.lgLineHeight,
        color = Color.Unspecified
    )

    /** 18.sp / 26.sp — Brand wordmark `AnGe-Gravity`, Markdown H2 (maps to `titleLarge`). */
    val xl = TextStyle(
        fontFamily = OnyxFont.Sans,
        fontWeight = FontWeight.SemiBold,
        fontSize = OnyxFont.xl,
        lineHeight = OnyxFont.xlLineHeight,
        color = Color.Unspecified
    )

    /** 20.sp / 28.sp — Welcome headline, Markdown H1 (maps to `headlineSmall`). */
    val xxl = TextStyle(
        fontFamily = OnyxFont.Sans,
        fontWeight = FontWeight.Bold,
        fontSize = OnyxFont.xxl,
        lineHeight = OnyxFont.xxlLineHeight,
        color = Color.Unspecified
    )

    /** Base tabular-numerals style (`FontFamily.Default` + `fontFeatureSettings = "tnum"`). */
    val tabular = TextStyle(
        fontFamily = OnyxFont.Sans,
        fontFeatureSettings = OnyxFont.TabularFeatureSettings,
        color = Color.Unspecified
    )

    /** Monospace tokens for genuine code/terminal/diff surfaces. */
    val monoXs = TextStyle(
        fontFamily = OnyxFont.Mono,
        fontWeight = FontWeight.Normal,
        fontSize = OnyxFont.xs,
        lineHeight = OnyxFont.xsLineHeight,
        color = Color.Unspecified
    )

    val monoSm = TextStyle(
        fontFamily = OnyxFont.Mono,
        fontWeight = FontWeight.Normal,
        fontSize = OnyxFont.sm,
        lineHeight = OnyxFont.smLineHeight,
        color = Color.Unspecified
    )

    val monoCompact = TextStyle(
        fontFamily = OnyxFont.Mono,
        fontWeight = FontWeight.Normal,
        fontSize = OnyxFont.compact,
        lineHeight = OnyxFont.compactLineHeight,
        color = Color.Unspecified
    )

    /** Full Material3 [Typography] mapping across all 15 slots using [FontFamily.Default]. */
    val materialTypography = Typography(
        displayLarge = xxl,
        displayMedium = xxl,
        displaySmall = xxl,
        headlineLarge = xxl,
        headlineMedium = xxl,
        headlineSmall = xxl,
        titleLarge = xl,
        titleMedium = lg,
        titleSmall = base.copy(fontWeight = FontWeight.SemiBold),
        bodyLarge = md,
        bodyMedium = base,
        bodySmall = sm,
        labelLarge = compact,
        labelMedium = sm.copy(fontWeight = FontWeight.Medium),
        labelSmall = xs
    )
}

/**
 * Convenience shorthand for Onyx text styles and tabular-numeral helpers.
 */
object OnyxType {
    const val tabularFeature: String = OnyxFont.TabularFeatureSettings

    /** Pass to `Text(..., style = OnyxType.tabular)` for aligned sans-serif numbers. */
    val tabular: TextStyle = OnyxTypography.tabular

    val xs: TextStyle = OnyxTypography.xs
    val sm: TextStyle = OnyxTypography.sm
    val compact: TextStyle = OnyxTypography.compact
    val base: TextStyle = OnyxTypography.base
    val md: TextStyle = OnyxTypography.md
    val lg: TextStyle = OnyxTypography.lg
    val xl: TextStyle = OnyxTypography.xl
    val xxl: TextStyle = OnyxTypography.xxl

    val monoXs: TextStyle = OnyxTypography.monoXs
    val monoSm: TextStyle = OnyxTypography.monoSm
    val monoCompact: TextStyle = OnyxTypography.monoCompact

    fun tabularStyle(
        fontSize: TextUnit = TextUnit.Unspecified,
        lineHeight: TextUnit = TextUnit.Unspecified,
        fontWeight: FontWeight? = null
    ): TextStyle = TextStyle(
        fontFamily = OnyxFont.Sans,
        fontWeight = fontWeight,
        fontSize = fontSize,
        lineHeight = lineHeight,
        fontFeatureSettings = OnyxFont.TabularFeatureSettings,
        color = Color.Unspecified
    )
}

fun TextStyle.withTabularNums(): TextStyle = copy(
    fontFamily = OnyxFont.Sans,
    fontFeatureSettings = OnyxFont.TabularFeatureSettings
)

val Typography: Typography = OnyxTypography.materialTypography
