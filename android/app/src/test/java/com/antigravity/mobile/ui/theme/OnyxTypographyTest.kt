package com.antigravity.mobile.ui.theme

import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

class OnyxTypographyTest {

    @Test
    fun labelSmallUsesSansSerifDefaultNotMonospace() {
        assertEquals(FontFamily.Default, Typography.labelSmall.fontFamily)
        assertNotEquals(FontFamily.Monospace, Typography.labelSmall.fontFamily)
        assertEquals(11.sp, Typography.labelSmall.fontSize)
        assertEquals(16.sp, Typography.labelSmall.lineHeight)
    }

    @Test
    fun onyxEightLevelScaleMatchesAntigravitySpec() {
        assertEquals(11.sp, OnyxFont.xs)
        assertEquals(16.sp, OnyxFont.xsLineHeight)
        assertEquals(12.sp, OnyxFont.sm)
        assertEquals(16.sp, OnyxFont.smLineHeight)
        assertEquals(13.sp, OnyxFont.compact)
        assertEquals(18.sp, OnyxFont.compactLineHeight)
        assertEquals(14.sp, OnyxFont.base)
        assertEquals(20.sp, OnyxFont.baseLineHeight)
        assertEquals(15.sp, OnyxFont.md)
        assertEquals(22.sp, OnyxFont.mdLineHeight)
        assertEquals(16.sp, OnyxFont.lg)
        assertEquals(24.sp, OnyxFont.lgLineHeight)
        assertEquals(18.sp, OnyxFont.xl)
        assertEquals(26.sp, OnyxFont.xlLineHeight)
        assertEquals(20.sp, OnyxFont.xxl)
        assertEquals(28.sp, OnyxFont.xxlLineHeight)
    }

    @Test
    fun materialTypographySlotsMapCleanlyToEightLevelScale() {
        assertEquals(11.sp, Typography.labelSmall.fontSize)
        assertEquals(16.sp, Typography.labelSmall.lineHeight)
        assertEquals(12.sp, Typography.bodySmall.fontSize)
        assertEquals(16.sp, Typography.bodySmall.lineHeight)
        assertEquals(12.sp, Typography.labelMedium.fontSize)
        assertEquals(16.sp, Typography.labelMedium.lineHeight)
        assertEquals(13.sp, Typography.labelLarge.fontSize)
        assertEquals(18.sp, Typography.labelLarge.lineHeight)
        assertEquals(14.sp, Typography.bodyMedium.fontSize)
        assertEquals(20.sp, Typography.bodyMedium.lineHeight)
        assertEquals(14.sp, Typography.titleSmall.fontSize)
        assertEquals(20.sp, Typography.titleSmall.lineHeight)
        assertEquals(15.sp, Typography.bodyLarge.fontSize)
        assertEquals(22.sp, Typography.bodyLarge.lineHeight)
        assertEquals(16.sp, Typography.titleMedium.fontSize)
        assertEquals(24.sp, Typography.titleMedium.lineHeight)
        assertEquals(18.sp, Typography.titleLarge.fontSize)
        assertEquals(26.sp, Typography.titleLarge.lineHeight)
        assertEquals(20.sp, Typography.headlineSmall.fontSize)
        assertEquals(28.sp, Typography.headlineSmall.lineHeight)

        val allSlots = listOf(
            Typography.displayLarge,
            Typography.displayMedium,
            Typography.displaySmall,
            Typography.headlineLarge,
            Typography.headlineMedium,
            Typography.headlineSmall,
            Typography.titleLarge,
            Typography.titleMedium,
            Typography.titleSmall,
            Typography.bodyLarge,
            Typography.bodyMedium,
            Typography.bodySmall,
            Typography.labelLarge,
            Typography.labelMedium,
            Typography.labelSmall
        )
        val allowedWeights = setOf(
            FontWeight.Normal,
            FontWeight.Medium,
            FontWeight.SemiBold,
            FontWeight.Bold
        )
        allSlots.forEach { style ->
            assertEquals(FontFamily.Default, style.fontFamily)
            assertEquals(true, style.fontWeight in allowedWeights)
        }
    }

    @Test
    fun tabularTokensUseSansWithTnumFeature() {
        assertEquals("tnum", OnyxFont.TabularFeatureSettings)
        assertEquals("tnum", OnyxType.tabular.fontFeatureSettings)
        assertEquals(FontFamily.Default, OnyxType.tabular.fontFamily)

        val styled = Typography.bodySmall.withTabularNums()
        assertEquals(FontFamily.Default, styled.fontFamily)
        assertEquals("tnum", styled.fontFeatureSettings)
    }

    @Test
    fun monospaceTokensRemainExplicitlyScoped() {
        assertEquals(FontFamily.Monospace, OnyxTypography.monoXs.fontFamily)
        assertEquals(11.sp, OnyxTypography.monoXs.fontSize)
        assertEquals(FontFamily.Monospace, OnyxTypography.monoSm.fontFamily)
        assertEquals(12.sp, OnyxTypography.monoSm.fontSize)
        assertEquals(FontFamily.Monospace, OnyxTypography.monoCompact.fontFamily)
        assertEquals(13.sp, OnyxTypography.monoCompact.fontSize)
    }
}
