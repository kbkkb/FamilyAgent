package com.familyagent.app.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp

object LiquidTokens {
    // Warm sunlit pearl-ivory -> misty glacier sky ambient canvas (matched to concept mockup)
    val CanvasWarmIvory = Color(0xFFFAF6EE)
    val CanvasPearlMid = Color(0xFFF1F5FB)
    val CanvasGlacierBlue = Color(0xFFDCEBF8)
    val CanvasAuraSky = Color(0xFFBFE0FA)
    val CanvasAuraChampagne = Color(0xFFFCECD4)
    val CanvasAuraLavender = Color(0xFFE2E6FA)

    // Frosted glass fills (high legibility for long reading & elderly users)
    val GlassSurfaceHigh = Color(0xE0FFFFFF)     // 88% crisp white pearl
    val GlassSurfaceMid = Color(0xC7FFFFFF)      // 78% primary frosted card
    val GlassSurfaceSoft = Color(0x9EFFFFFF)     // 62% floating pill / bar
    val GlassSurfaceTintBlue = Color(0xCCF2F7FE) // subtle cool tail gradient
    val GlassTrack = Color(0x66CBD8E8)           // recessed segmented bar track

    // Specular Fresnel rim highlights
    val RimBright = Color(0xF5FFFFFF)
    val RimSoft = Color(0x73FFFFFF)
    val RimCool = Color(0x99C7DCF2)
    val RimSubtle = Color(0x4094A9C4)
    val ShadowCool = Color(0x241E3A5F)
    val ShadowSapphire = Color(0x451668F3)

    // Brand accents
    val SapphireStart = Color(0xFF3390FF)
    val SapphireEnd = Color(0xFF1668F3)
    val SapphireSoft = Color(0x210A84FF)
    val SapphireText = Color(0xFF0E5BD8)

    // Semantic accents
    val EmeraldLive = Color(0xFF0D9488)
    val EmeraldSoft = Color(0x1F0D9488)
    val AmberStar = Color(0xFFF5A623)
    val CoralStart = Color(0xFFF25549)
    val CoralEnd = Color(0xFFD9362B)
    val CoralSoft = Color(0x1FDC2626)

    // Ink hierarchy
    val InkPrimary = Color(0xFF0F172A)
    val InkSecondary = Color(0xFF475569)
    val InkMuted = Color(0xFF64748B)
    val Hairline = Color(0x2E64748B)

    // Midnight obsidian-aurora voice call palette
    val NightBase = Color(0xFF09101E)
    val NightMid = Color(0xFF0D2034)
    val NightAurora = Color(0xFF164B66)
    val NightGlassFill = Color(0x1AFFFFFF)
    val NightGlassRim = Color(0x42FFFFFF)
    val NightMintDot = Color(0xFF34D399)
}

private val LiquidLightColors = lightColorScheme(
    primary = LiquidTokens.SapphireEnd,
    onPrimary = Color.White,
    primaryContainer = Color(0xFFDCEBFF),
    onPrimaryContainer = Color(0xFF0B3D91),
    secondary = LiquidTokens.EmeraldLive,
    onSecondary = Color.White,
    secondaryContainer = Color(0xFFD7F3EF),
    onSecondaryContainer = Color(0xFF0B4F4A),
    tertiary = Color(0xFF5E5CE6),
    onTertiary = Color.White,
    tertiaryContainer = Color(0xFFE6E6FC),
    onTertiaryContainer = Color(0xFF282680),
    background = LiquidTokens.CanvasPearlMid,
    onBackground = LiquidTokens.InkPrimary,
    surface = LiquidTokens.GlassSurfaceHigh,
    onSurface = LiquidTokens.InkPrimary,
    surfaceVariant = Color(0xD9EAF1F9),
    onSurfaceVariant = LiquidTokens.InkSecondary,
    outline = Color(0x6694A3B8),
    outlineVariant = LiquidTokens.Hairline,
    error = LiquidTokens.CoralEnd,
    onError = Color.White,
    errorContainer = Color(0xFFFEE2E2),
    onErrorContainer = Color(0xFF991B1B)
)

private val LiquidShapes = Shapes(
    extraSmall = RoundedCornerShape(10.dp),
    small = RoundedCornerShape(14.dp),
    medium = RoundedCornerShape(20.dp),
    large = RoundedCornerShape(24.dp),
    extraLarge = RoundedCornerShape(28.dp)
)

@Composable
fun FamilyAgentTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = LiquidLightColors,
        shapes = LiquidShapes,
        content = content
    )
}
