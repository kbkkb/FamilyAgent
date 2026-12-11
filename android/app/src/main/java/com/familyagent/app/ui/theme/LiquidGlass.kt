package com.familyagent.app.ui.theme

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextFieldColors
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/**
 * Airy sunlit champagne-ivory to misty glacier-blue ambient mesh backdrop inspired by Apple Liquid Glass.
 * Drawn via pure GPU shader gradients (zero heavy offscreen blur pass) for smooth 60fps across API 26–35.
 */
@Composable
fun LiquidGlassBackdrop(
    modifier: Modifier = Modifier,
    content: @Composable BoxScope.() -> Unit
) {
    Box(modifier = modifier.fillMaxSize()) {
        Canvas(modifier = Modifier.fillMaxSize()) {
            drawRect(
                brush = Brush.linearGradient(
                    colors = listOf(
                        LiquidTokens.CanvasWarmIvory,
                        LiquidTokens.CanvasPearlMid,
                        LiquidTokens.CanvasGlacierBlue
                    ),
                    start = Offset(0f, 0f),
                    end = Offset(size.width, size.height)
                )
            )
            // Top-left warm sunlit champagne caustic
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(
                        LiquidTokens.CanvasAuraChampagne.copy(alpha = 0.72f),
                        Color.Transparent
                    ),
                    center = Offset(size.width * 0.12f, size.height * 0.08f),
                    radius = size.maxDimension * 0.50f
                ),
                radius = size.maxDimension * 0.50f,
                center = Offset(size.width * 0.12f, size.height * 0.08f)
            )
            // Mid-right misty glacier sky aura
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(
                        LiquidTokens.CanvasAuraSky.copy(alpha = 0.62f),
                        Color.Transparent
                    ),
                    center = Offset(size.width * 0.92f, size.height * 0.42f),
                    radius = size.maxDimension * 0.55f
                ),
                radius = size.maxDimension * 0.55f,
                center = Offset(size.width * 0.92f, size.height * 0.42f)
            )
            // Bottom-left soft glacier-lavender prism glow
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(
                        LiquidTokens.CanvasAuraLavender.copy(alpha = 0.55f),
                        Color.Transparent
                    ),
                    center = Offset(size.width * 0.18f, size.height * 0.88f),
                    radius = size.maxDimension * 0.48f
                ),
                radius = size.maxDimension * 0.48f,
                center = Offset(size.width * 0.18f, size.height * 0.88f)
            )
        }
        content()
    }
}

fun liquidRimBrush(strong: Boolean = false): Brush = Brush.linearGradient(
    colors = if (strong) {
        listOf(
            Color.White.copy(alpha = 0.98f),
            Color.White.copy(alpha = 0.56f),
            LiquidTokens.RimCool.copy(alpha = 0.78f),
            Color.White.copy(alpha = 0.82f)
        )
    } else {
        listOf(
            LiquidTokens.RimBright,
            LiquidTokens.RimSoft,
            LiquidTokens.RimCool.copy(alpha = 0.58f),
            Color.White.copy(alpha = 0.72f)
        )
    }
)

fun liquidFillBrush(highlighted: Boolean = false, alphaBoost: Float = 0f): Brush = Brush.verticalGradient(
    colors = if (highlighted) {
        listOf(
            Color.White.copy(alpha = (0.90f + alphaBoost).coerceAtMost(0.97f)),
            Color(0xFFEAF3FE).copy(alpha = (0.80f + alphaBoost).coerceAtMost(0.93f))
        )
    } else {
        listOf(
            Color.White.copy(alpha = (0.84f + alphaBoost).coerceAtMost(0.96f)),
            Color(0xFFF3F7FC).copy(alpha = (0.74f + alphaBoost).coerceAtMost(0.92f))
        )
    }
)

fun liquidSapphireBrush(): Brush = Brush.linearGradient(
    colors = listOf(LiquidTokens.SapphireStart, LiquidTokens.SapphireEnd)
)

/**
 * Elevated Liquid Glass container with layered luminous vertical tint, Fresnel diagonal white specular rim,
 * and soft diffused cool-slate ambient shadow.
 */
@Composable
fun GlassCard(
    modifier: Modifier = Modifier,
    shape: Shape = RoundedCornerShape(22.dp),
    highlighted: Boolean = false,
    elevation: Dp = 10.dp,
    contentPadding: PaddingValues = PaddingValues(16.dp),
    onClick: (() -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit
) {
    val baseMod = modifier
        .shadow(
            elevation = elevation,
            shape = shape,
            ambientColor = LiquidTokens.ShadowCool,
            spotColor = LiquidTokens.ShadowCool,
            clip = false
        )
        .clip(shape)
        .background(brush = liquidFillBrush(highlighted = highlighted))
        .border(
            width = 1.dp,
            brush = liquidRimBrush(strong = highlighted),
            shape = shape
        )
        .let { m -> if (onClick != null) m.clickable(onClick = onClick) else m }

    Column(
        modifier = baseMod.padding(contentPadding),
        content = content
    )
}

/**
 * Floating iOS 26-style Liquid Glass capsule top bar hovering with comfortable horizontal inset.
 */
@Composable
fun LiquidTopBar(
    title: String,
    modifier: Modifier = Modifier,
    subtitle: String? = null,
    navigation: (@Composable () -> Unit)? = null,
    actions: (@Composable RowScope.() -> Unit)? = null
) {
    Box(
        modifier = modifier
            .fillMaxWidth()
            .statusBarsPadding()
            .padding(horizontal = 12.dp, vertical = 8.dp)
    ) {
        val pillShape = RoundedCornerShape(30.dp)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .shadow(
                    elevation = 14.dp,
                    shape = pillShape,
                    ambientColor = LiquidTokens.ShadowCool,
                    spotColor = LiquidTokens.ShadowCool,
                    clip = false
                )
                .clip(pillShape)
                .background(
                    brush = Brush.verticalGradient(
                        listOf(
                            Color.White.copy(alpha = 0.86f),
                            Color(0xFFF1F6FC).copy(alpha = 0.72f)
                        )
                    )
                )
                .border(1.1.dp, liquidRimBrush(strong = true), pillShape)
                .padding(horizontal = 8.dp, vertical = 7.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            if (navigation != null) {
                navigation()
            }
            Column(
                modifier = Modifier
                    .weight(1f)
                    .padding(horizontal = 4.dp),
                verticalArrangement = Arrangement.Center
            ) {
                Text(
                    text = title,
                    fontSize = 17.sp,
                    fontWeight = FontWeight.Bold,
                    color = LiquidTokens.InkPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                if (!subtitle.isNullOrBlank()) {
                    Text(
                        text = subtitle,
                        fontSize = 11.5.sp,
                        color = LiquidTokens.InkMuted,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
            if (actions != null) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    content = actions
                )
            }
        }
    }
}

/**
 * Circular recessed/frosted glass icon button placed inside LiquidTopBar and floating docks.
 */
@Composable
fun GlassCircleButton(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    size: Dp = 38.dp,
    active: Boolean = false,
    dark: Boolean = false,
    accentBrush: Brush? = null,
    contentTint: Color = if (dark) Color.White else if (active) LiquidTokens.SapphireEnd else LiquidTokens.InkPrimary,
    content: @Composable BoxScope.() -> Unit
) {
    val bgMod = when {
        accentBrush != null -> Modifier.background(accentBrush, CircleShape)
        dark -> Modifier.background(LiquidTokens.NightGlassFill, CircleShape)
        active -> Modifier.background(Color(0xFFDCEBFF), CircleShape)
        else -> Modifier.background(
            Brush.verticalGradient(
                listOf(Color.White.copy(alpha = 0.92f), Color(0xFFEAF1F9).copy(alpha = 0.78f))
            ),
            CircleShape
        )
    }
    val borderBrush = if (dark) {
        Brush.verticalGradient(listOf(Color.White.copy(alpha = 0.42f), Color.White.copy(alpha = 0.14f)))
    } else if (accentBrush != null) {
        Brush.verticalGradient(listOf(Color.White.copy(alpha = 0.52f), Color.White.copy(alpha = 0.10f)))
    } else {
        liquidRimBrush(strong = false)
    }
    Box(
        modifier = modifier
            .size(size)
            .shadow(
                elevation = if (accentBrush != null) 8.dp else if (dark) 0.dp else 4.dp,
                shape = CircleShape,
                ambientColor = if (accentBrush != null) LiquidTokens.ShadowSapphire else LiquidTokens.ShadowCool,
                spotColor = if (accentBrush != null) LiquidTokens.ShadowSapphire else LiquidTokens.ShadowCool
            )
            .clip(CircleShape)
            .then(bgMod)
            .border(1.dp, borderBrush, CircleShape)
            .clickable(onClick = onClick),
        contentAlignment = Alignment.Center
    ) {
        CompositionLocalProvider(LocalContentColor provides contentTint) {
            content()
        }
    }
}

/**
 * Recessed translucent segmented capsule switcher matching iOS 26 Liquid Glass tab control.
 */
@Composable
fun LiquidSegmentedBar(
    options: List<String>,
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
    modifier: Modifier = Modifier
) {
    val trackShape = RoundedCornerShape(999.dp)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(trackShape)
            .background(LiquidTokens.GlassTrack)
            .border(0.8.dp, Color.White.copy(alpha = 0.65f), trackShape)
            .padding(4.dp),
        horizontalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        options.forEachIndexed { idx, label ->
            val selected = idx == selectedIndex
            val itemShape = RoundedCornerShape(999.dp)
            Box(
                modifier = Modifier
                    .weight(1f)
                    .height(36.dp)
                    .then(
                        if (selected) {
                            Modifier
                                .shadow(6.dp, itemShape, ambientColor = LiquidTokens.ShadowCool, spotColor = LiquidTokens.ShadowCool)
                                .clip(itemShape)
                                .background(
                                    Brush.verticalGradient(listOf(Color.White.copy(alpha = 0.96f), Color(0xFFF2F7FC).copy(alpha = 0.90f)))
                                )
                                .border(0.9.dp, Color.White, itemShape)
                        } else {
                            Modifier.clip(itemShape)
                        }
                    )
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null
                    ) { onSelect(idx) },
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = label,
                    fontSize = 13.sp,
                    fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
                    color = if (selected) LiquidTokens.InkPrimary else LiquidTokens.InkSecondary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(horizontal = 6.dp)
                )
            }
        }
    }
}

/**
 * Sleek tinted capsule badge pill with subtle white glass outline.
 */
@Composable
fun GlassBadge(
    text: String,
    modifier: Modifier = Modifier,
    containerColor: Color = Color.White.copy(alpha = 0.72f),
    contentColor: Color = LiquidTokens.InkSecondary,
    borderColor: Color = Color.White.copy(alpha = 0.85f),
    fontWeight: FontWeight = FontWeight.SemiBold
) {
    Surface(
        modifier = modifier,
        shape = RoundedCornerShape(999.dp),
        color = containerColor,
        contentColor = contentColor,
        border = BorderStroke(0.8.dp, borderColor)
    ) {
        Text(
            text = text,
            fontSize = 11.5.sp,
            fontWeight = fontWeight,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp)
        )
    }
}

/**
 * Vibrant sapphire-gradient capsule CTA button with subtle specular top edge rim.
 */
@Composable
fun LiquidPrimaryButton(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    height: Dp = 48.dp,
    content: @Composable RowScope.() -> Unit
) {
    val shape = RoundedCornerShape(999.dp)
    val brush = if (enabled) liquidSapphireBrush()
    else Brush.horizontalGradient(listOf(Color(0xFF94A3B8), Color(0xFF94A3B8)))

    Row(
        modifier = modifier
            .height(height)
            .shadow(
                elevation = if (enabled) 10.dp else 0.dp,
                shape = shape,
                ambientColor = LiquidTokens.ShadowSapphire,
                spotColor = LiquidTokens.ShadowSapphire
            )
            .clip(shape)
            .background(brush)
            .border(
                1.dp,
                Brush.verticalGradient(listOf(Color.White.copy(alpha = 0.55f), Color.White.copy(alpha = 0.08f))),
                shape
            )
            .let { m -> if (enabled) m.clickable(onClick = onClick) else m }
            .padding(horizontal = 20.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center
    ) {
        CompositionLocalProvider(LocalContentColor provides Color.White) {
            content()
        }
    }
}

@Composable
fun liquidTextFieldColors(): TextFieldColors = OutlinedTextFieldDefaults.colors(
    focusedContainerColor = Color.White.copy(alpha = 0.86f),
    unfocusedContainerColor = Color.White.copy(alpha = 0.62f),
    focusedBorderColor = LiquidTokens.SapphireStart,
    unfocusedBorderColor = Color(0x5294A9C4),
    focusedTextColor = LiquidTokens.InkPrimary,
    unfocusedTextColor = LiquidTokens.InkPrimary,
    cursorColor = LiquidTokens.SapphireEnd
)
