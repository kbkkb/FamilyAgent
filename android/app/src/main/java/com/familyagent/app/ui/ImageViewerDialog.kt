package com.familyagent.app.ui

import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.ImageDecoder
import android.media.MediaScannerConnection
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.widget.Toast
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animate
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.calculateCentroid
import androidx.compose.foundation.gestures.calculatePan
import androidx.compose.foundation.gestures.calculateZoom
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.ZoomIn
import androidx.compose.material.icons.filled.ZoomOut
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChanged
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.core.content.FileProvider
import com.familyagent.app.ui.theme.GlassCircleButton
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.roundToInt

data class ViewerImageItem(
    val path: String,
    val title: String = "图片预览"
)

internal data class DecodedImageInfo(
    val bitmap: ImageBitmap,
    val origWidth: Int,
    val origHeight: Int,
    val fileSizeBytes: Long
)

/**
 * Decodes a local image file on IO dispatcher with safe downsampling and automatic EXIF orientation
 * handling (via ImageDecoder on API 28+).
 */
internal suspend fun loadDecodedImageBitmap(path: String, maxDimensionPx: Int): DecodedImageInfo? =
    withContext(Dispatchers.IO) {
        if (path.isBlank()) return@withContext null
        val file = File(path)
        if (!file.exists() || file.length() <= 0L) return@withContext null
        val fileSize = file.length()

        runCatching {
            val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            BitmapFactory.decodeFile(path, bounds)
            val rawW = bounds.outWidth
            val rawH = bounds.outHeight

            val decoded: Bitmap? = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                val src = ImageDecoder.createSource(file)
                ImageDecoder.decodeBitmap(src) { decoder, info, _ ->
                    decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
                    val w = info.size.width
                    val h = info.size.height
                    val longest = max(w, h)
                    if (longest > maxDimensionPx && maxDimensionPx > 0) {
                        val ratio = maxDimensionPx.toFloat() / longest.toFloat()
                        decoder.setTargetSize(
                            (w * ratio).roundToInt().coerceAtLeast(1),
                            (h * ratio).roundToInt().coerceAtLeast(1)
                        )
                    }
                }
            } else {
                var sample = 1
                if (rawW > 0 && rawH > 0 && maxDimensionPx > 0) {
                    var longest = max(rawW, rawH)
                    while (longest / 2 >= maxDimensionPx) {
                        longest /= 2
                        sample *= 2
                    }
                }
                val opts = BitmapFactory.Options().apply { inSampleSize = sample }
                BitmapFactory.decodeFile(path, opts)
            }

            decoded?.let { bmp ->
                val reportW = if (rawW > 0) rawW else bmp.width
                val reportH = if (rawH > 0) rawH else bmp.height
                // If ImageDecoder rotated a 90/270 deg EXIF image, align reported dimensions to decoded orientation.
                val swapped = (bmp.width > bmp.height) != (reportW > reportH) && reportW > 0 && reportH > 0
                DecodedImageInfo(
                    bitmap = bmp.asImageBitmap(),
                    origWidth = if (swapped) reportH else reportW,
                    origHeight = if (swapped) reportW else reportH,
                    fileSizeBytes = fileSize
                )
            }
        }.getOrNull()
    }

@Composable
fun ImageViewerDialog(
    images: List<ViewerImageItem>,
    initialIndex: Int,
    onDismiss: () -> Unit
) {
    if (images.isEmpty()) return
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val density = LocalDensity.current

    var currentIndex by remember(images, initialIndex) {
        mutableIntStateOf(initialIndex.coerceIn(0, images.lastIndex))
    }
    val currentItem = images[currentIndex.coerceIn(0, images.lastIndex)]

    var showHud by remember { mutableStateOf(true) }
    var savingToGallery by remember(currentItem.path) { mutableStateOf(false) }

    var containerSize by remember { mutableStateOf(IntSize.Zero) }
    var scale by remember { mutableFloatStateOf(1f) }
    var offsetX by remember { mutableFloatStateOf(0f) }
    var offsetY by remember { mutableFloatStateOf(0f) }
    var dismissDragY by remember { mutableFloatStateOf(0f) }
    var pagerDragX by remember { mutableFloatStateOf(0f) }
    var animJob by remember { mutableStateOf<Job?>(null) }

    val decodedInfo by produceState<DecodedImageInfo?>(initialValue = null, key1 = currentItem.path) {
        value = loadDecodedImageBitmap(currentItem.path, maxDimensionPx = 4096)
    }

    // Reset zoom/pan cleanly whenever switching to another image in the gallery.
    LaunchedEffect(currentIndex) {
        animJob?.cancel()
        scale = 1f
        offsetX = 0f
        offsetY = 0f
        dismissDragY = 0f
        pagerDragX = 0f
    }

    fun clampOffset(rawX: Float, rawY: Float, targetScale: Float): Offset {
        if (targetScale <= 1.001f || containerSize.width <= 0 || containerSize.height <= 0) {
            return Offset.Zero
        }
        val boxW = containerSize.width.toFloat()
        val boxH = containerSize.height.toFloat()
        val bmp = decodedInfo?.bitmap
        val fitW: Float
        val fitH: Float
        if (bmp != null && bmp.width > 0 && bmp.height > 0) {
            val imgAspect = bmp.width.toFloat() / bmp.height.toFloat()
            val boxAspect = boxW / boxH
            if (imgAspect > boxAspect) {
                fitW = boxW
                fitH = boxW / imgAspect
            } else {
                fitH = boxH
                fitW = boxH * imgAspect
            }
        } else {
            fitW = boxW
            fitH = boxH
        }
        val maxX = ((fitW * targetScale - boxW) / 2f).coerceAtLeast(0f)
        val maxY = ((fitH * targetScale - boxH) / 2f).coerceAtLeast(0f)
        return Offset(
            x = rawX.coerceIn(-maxX, maxX),
            y = rawY.coerceIn(-maxY, maxY)
        )
    }

    fun animateTransformTo(targetScale: Float, targetOffset: Offset, durationMs: Int = 220) {
        animJob?.cancel()
        val startScale = scale
        val startX = offsetX
        val startY = offsetY
        val clamped = clampOffset(targetOffset.x, targetOffset.y, targetScale)
        animJob = scope.launch {
            animate(
                initialValue = 0f,
                targetValue = 1f,
                animationSpec = tween(durationMillis = durationMs, easing = FastOutSlowInEasing)
            ) { t, _ ->
                scale = startScale + (targetScale - startScale) * t
                offsetX = startX + (clamped.x - startX) * t
                offsetY = startY + (clamped.y - startY) * t
            }
        }
    }

    fun stepZoom(zoomIn: Boolean) {
        val stops = listOf(1f, 1.8f, 2.6f, 3.8f, 5f)
        val target = if (zoomIn) {
            stops.firstOrNull { it > scale + 0.12f } ?: 5f
        } else {
            stops.lastOrNull { it < scale - 0.12f } ?: 1f
        }
        val ratio = if (scale > 0.01f) target / scale else 1f
        val nextOffset = if (target <= 1.01f) Offset.Zero else Offset(offsetX * ratio, offsetY * ratio)
        animateTransformTo(target, nextOffset)
    }

    val dismissThresholdPx = with(density) { 128.dp.toPx() }
    val swipeThresholdPx = with(density) { 86.dp.toPx() }
    val dismissFraction = (abs(dismissDragY) / (dismissThresholdPx * 2.2f)).coerceIn(0f, 1f)
    val backdropAlpha = (0.95f - dismissFraction * 0.58f).coerceIn(0.32f, 0.95f)
    val dismissScale = (1f - dismissFraction * 0.14f).coerceIn(0.84f, 1f)

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(
            usePlatformDefaultWidth = false,
            decorFitsSystemWindows = false
        )
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = backdropAlpha))
                .onSizeChanged { containerSize = it }
                .pointerInput(currentItem.path) {
                    detectTapGestures(
                        onTap = { showHud = !showHud },
                        onDoubleTap = { tapOffset ->
                            if (scale > 1.08f) {
                                animateTransformTo(1f, Offset.Zero)
                            } else {
                                val targetScale = 2.6f
                                val center = Offset(size.width / 2f, size.height / 2f)
                                val dx = tapOffset.x - center.x
                                val dy = tapOffset.y - center.y
                                // Keep tapped detail right under the finger as we zoom in.
                                val rawOffset = Offset(
                                    x = dx * (1f - targetScale),
                                    y = dy * (1f - targetScale)
                                )
                                animateTransformTo(targetScale, rawOffset)
                            }
                        }
                    )
                }
                .pointerInput(currentItem.path, images.size, currentIndex) {
                    val touchSlop = viewConfiguration.touchSlop
                    awaitEachGesture {
                        awaitFirstDown(requireUnconsumed = false)
                        animJob?.cancel()
                        var gestureMode = 0 // 0=undecided, 1=transform(pinch/pan), 2=dismissY, 3=pagerX
                        var accumX = 0f
                        var accumY = 0f

                        do {
                            val event = awaitPointerEvent()
                            val pressedCount = event.changes.count { it.pressed }
                            val zoomChange = event.calculateZoom()
                            val panChange = event.calculatePan()

                            if (pressedCount >= 2) {
                                gestureMode = 1
                                dismissDragY = 0f
                                pagerDragX = 0f
                                val oldScale = scale
                                val newScale = (oldScale * zoomChange).coerceIn(0.85f, 5.2f)
                                val centroid = event.calculateCentroid(useCurrent = true)
                                val center = Offset(size.width / 2f, size.height / 2f)
                                val ratio = if (oldScale > 0.01f) newScale / oldScale else 1f
                                val rawX = (centroid.x - center.x) * (1f - ratio) + offsetX * ratio + panChange.x
                                val rawY = (centroid.y - center.y) * (1f - ratio) + offsetY * ratio + panChange.y
                                scale = newScale
                                val clamped = if (newScale > 1f) clampOffset(rawX, rawY, newScale) else Offset.Zero
                                offsetX = clamped.x
                                offsetY = clamped.y
                                event.changes.forEach { if (it.positionChanged()) it.consume() }
                            } else if (pressedCount == 1) {
                                if (scale > 1.03f || gestureMode == 1) {
                                    accumX += panChange.x
                                    accumY += panChange.y
                                    if (gestureMode == 1 || abs(accumX) > touchSlop || abs(accumY) > touchSlop) {
                                        gestureMode = 1
                                        val clamped = clampOffset(offsetX + panChange.x, offsetY + panChange.y, scale)
                                        offsetX = clamped.x
                                        offsetY = clamped.y
                                        event.changes.forEach { if (it.positionChanged()) it.consume() }
                                    }
                                } else {
                                    accumX += panChange.x
                                    accumY += panChange.y
                                    if (gestureMode == 0 && (abs(accumX) > touchSlop || abs(accumY) > touchSlop)) {
                                        gestureMode = if (abs(accumY) >= abs(accumX) || images.size <= 1) 2 else 3
                                    }
                                    when (gestureMode) {
                                        2 -> {
                                            dismissDragY += panChange.y
                                            event.changes.forEach { if (it.positionChanged()) it.consume() }
                                        }
                                        3 -> {
                                            val atEdge = (currentIndex == 0 && pagerDragX + panChange.x > 0f) ||
                                                (currentIndex == images.lastIndex && pagerDragX + panChange.x < 0f)
                                            pagerDragX += if (atEdge) panChange.x * 0.28f else panChange.x
                                            event.changes.forEach { if (it.positionChanged()) it.consume() }
                                        }
                                    }
                                }
                            }
                        } while (event.changes.any { it.pressed })

                        // Handle post-release bounce, dismiss, or gallery page switch.
                        if (scale < 1f) {
                            animateTransformTo(1f, Offset.Zero, durationMs = 180)
                        } else if (scale > 5f) {
                            animateTransformTo(5f, Offset(offsetX, offsetY), durationMs = 160)
                        }

                        if (gestureMode == 2) {
                            if (abs(dismissDragY) >= dismissThresholdPx) {
                                onDismiss()
                            } else {
                                val startY = dismissDragY
                                animJob?.cancel()
                                animJob = scope.launch {
                                    animate(startY, 0f, animationSpec = tween(180)) { v, _ ->
                                        dismissDragY = v
                                    }
                                }
                            }
                        } else if (gestureMode == 3) {
                            val moved = pagerDragX
                            when {
                                moved <= -swipeThresholdPx && currentIndex < images.lastIndex -> {
                                    currentIndex += 1
                                }
                                moved >= swipeThresholdPx && currentIndex > 0 -> {
                                    currentIndex -= 1
                                }
                                else -> {
                                    val startX = pagerDragX
                                    animJob?.cancel()
                                    animJob = scope.launch {
                                        animate(startX, 0f, animationSpec = tween(180)) { v, _ ->
                                            pagerDragX = v
                                        }
                                    }
                                }
                            }
                        }
                    }
                },
            contentAlignment = Alignment.Center
        ) {
            val info = decodedInfo
            if (info != null) {
                Image(
                    bitmap = info.bitmap,
                    contentDescription = currentItem.title,
                    contentScale = ContentScale.Fit,
                    modifier = Modifier
                        .fillMaxSize()
                        .graphicsLayer {
                            val effScale = scale * dismissScale
                            scaleX = effScale
                            scaleY = effScale
                            translationX = offsetX + pagerDragX
                            translationY = offsetY + dismissDragY
                        }
                )
            } else {
                Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    CircularProgressIndicator(color = Color.White, strokeWidth = 2.5.dp)
                    Text("正在加载原图…", color = Color.White.copy(alpha = 0.8f), fontSize = 13.sp)
                }
            }

            // Top translucent HUD bar
            AnimatedVisibility(
                visible = showHud && abs(dismissDragY) < 24f,
                enter = fadeIn(tween(150)),
                exit = fadeOut(tween(150)),
                modifier = Modifier.align(Alignment.TopCenter)
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(
                            Brush.verticalGradient(
                                listOf(Color.Black.copy(alpha = 0.62f), Color.Transparent)
                            )
                        )
                        .statusBarsPadding()
                        .padding(horizontal = 14.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    GlassCircleButton(
                        onClick = onDismiss,
                        dark = true,
                        size = 42.dp
                    ) {
                        Icon(Icons.Default.Close, contentDescription = "关闭预览", modifier = Modifier.size(21.dp))
                    }

                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = currentItem.title,
                            color = Color.White,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                        val metaParts = buildList {
                            if (images.size > 1) add("${currentIndex + 1} / ${images.size}")
                            info?.let {
                                if (it.origWidth > 0 && it.origHeight > 0) add("${it.origWidth}×${it.origHeight}")
                                add(formatFileSize(it.fileSizeBytes))
                            }
                        }
                        if (metaParts.isNotEmpty()) {
                            Text(
                                text = metaParts.joinToString(" · "),
                                color = Color.White.copy(alpha = 0.72f),
                                fontSize = 12.sp,
                                maxLines = 1
                            )
                        }
                    }

                    if (scale > 1.06f) {
                        val badgeShape = RoundedCornerShape(999.dp)
                        Box(
                            modifier = Modifier
                                .clip(badgeShape)
                                .background(Color.White.copy(alpha = 0.20f))
                                .border(0.8.dp, Color.White.copy(alpha = 0.36f), badgeShape)
                                .clickable { animateTransformTo(1f, Offset.Zero) }
                                .padding(horizontal = 11.dp, vertical = 6.dp)
                        ) {
                            Text(
                                text = "${"%.1f".format(scale)}x · 还原",
                                color = Color.White,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                        }
                    }
                }
            }

            // Bottom translucent Liquid Glass action dock
            AnimatedVisibility(
                visible = showHud && abs(dismissDragY) < 24f && info != null,
                enter = fadeIn(tween(150)),
                exit = fadeOut(tween(150)),
                modifier = Modifier.align(Alignment.BottomCenter)
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(
                            Brush.verticalGradient(
                                listOf(Color.Transparent, Color.Black.copy(alpha = 0.66f))
                            )
                        )
                        .navigationBarsPadding()
                        .padding(horizontal = 16.dp, vertical = 16.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = if (scale > 1.06f) "拖动查看细节 · 双击一键还原" else "双指或双击放大 · 下拉可关闭",
                        color = Color.White.copy(alpha = 0.62f),
                        fontSize = 11.5.sp
                    )
                    Surface(
                        shape = RoundedCornerShape(999.dp),
                        color = Color(0xCC18202C),
                        border = BorderStroke(0.9.dp, Color.White.copy(alpha = 0.24f))
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            if (images.size > 1) {
                                IconButton(
                                    onClick = { if (currentIndex > 0) currentIndex -= 1 },
                                    enabled = currentIndex > 0,
                                    modifier = Modifier.size(38.dp)
                                ) {
                                    Icon(
                                        Icons.AutoMirrored.Filled.KeyboardArrowLeft,
                                        contentDescription = "上一张",
                                        tint = Color.White.copy(alpha = if (currentIndex > 0) 0.95f else 0.30f)
                                    )
                                }
                                IconButton(
                                    onClick = { if (currentIndex < images.lastIndex) currentIndex += 1 },
                                    enabled = currentIndex < images.lastIndex,
                                    modifier = Modifier.size(38.dp)
                                ) {
                                    Icon(
                                        Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                        contentDescription = "下一张",
                                        tint = Color.White.copy(alpha = if (currentIndex < images.lastIndex) 0.95f else 0.30f)
                                    )
                                }
                            }

                            IconButton(
                                onClick = { stepZoom(zoomIn = false) },
                                enabled = scale > 1.05f,
                                modifier = Modifier.size(38.dp)
                            ) {
                                Icon(
                                    Icons.Default.ZoomOut,
                                    contentDescription = "缩小",
                                    tint = Color.White.copy(alpha = if (scale > 1.05f) 0.95f else 0.32f),
                                    modifier = Modifier.size(20.dp)
                                )
                            }
                            IconButton(
                                onClick = { stepZoom(zoomIn = true) },
                                enabled = scale < 4.9f,
                                modifier = Modifier.size(38.dp)
                            ) {
                                Icon(
                                    Icons.Default.ZoomIn,
                                    contentDescription = "放大",
                                    tint = Color.White.copy(alpha = if (scale < 4.9f) 0.95f else 0.32f),
                                    modifier = Modifier.size(20.dp)
                                )
                            }

                            ViewerActionChip(
                                icon = Icons.Default.Share,
                                label = "分享",
                                enabled = true,
                                onClick = {
                                    scope.launch {
                                        val res = withContext(Dispatchers.IO) {
                                            prepareShareImageIntent(context, currentItem.path)
                                        }
                                        res.fold(
                                            onSuccess = { intent ->
                                                context.startActivity(Intent.createChooser(intent, "分享原图"))
                                            },
                                            onFailure = {
                                                Toast.makeText(context, "分享失败：${it.message ?: "无法读取图片"}", Toast.LENGTH_SHORT).show()
                                            }
                                        )
                                    }
                                }
                            )

                            ViewerActionChip(
                                icon = Icons.Default.Download,
                                label = if (savingToGallery) "保存中" else "保存",
                                enabled = !savingToGallery,
                                highlighted = true,
                                onClick = {
                                    if (savingToGallery) return@ViewerActionChip
                                    savingToGallery = true
                                    scope.launch {
                                        val result = withContext(Dispatchers.IO) {
                                            saveImageToGallery(context, currentItem.path)
                                        }
                                        savingToGallery = false
                                        Toast.makeText(
                                            context,
                                            result.fold(
                                                onSuccess = { "已保存到相册（$it）" },
                                                onFailure = { "保存失败：${it.message ?: "请检查存储权限"}" }
                                            ),
                                            Toast.LENGTH_SHORT
                                        ).show()
                                    }
                                }
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ViewerActionChip(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    label: String,
    enabled: Boolean,
    highlighted: Boolean = false,
    onClick: () -> Unit
) {
    val shape = RoundedCornerShape(999.dp)
    Row(
        modifier = Modifier
            .clip(shape)
            .background(
                if (highlighted) Color(0xFF1A7BFF).copy(alpha = if (enabled) 0.92f else 0.45f)
                else Color.White.copy(alpha = if (enabled) 0.14f else 0.06f)
            )
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp)
    ) {
        Icon(icon, contentDescription = label, tint = Color.White, modifier = Modifier.size(16.dp))
        Text(
            text = label,
            color = Color.White,
            fontSize = 13.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1
        )
    }
}

private fun formatFileSize(bytes: Long): String {
    return when {
        bytes >= 1024L * 1024L -> "${"%.1f".format(bytes / (1024.0 * 1024.0))} MB"
        bytes >= 1024L -> "${max(1L, bytes / 1024L)} KB"
        else -> "$bytes B"
    }
}

private fun prepareShareImageIntent(context: Context, imagePath: String): Result<Intent> = runCatching {
    val src = File(imagePath)
    if (!src.exists() || src.length() == 0L) error("图片文件不存在")
    val ext = src.extension.lowercase().ifBlank { "png" }
    val mimeType = when (ext) {
        "jpg", "jpeg" -> "image/jpeg"
        "webp" -> "image/webp"
        else -> "image/png"
    }
    val cacheRoot = context.cacheDir.canonicalPath
    val filesRoot = context.filesDir.canonicalPath
    val canon = src.canonicalPath
    val shareFile = if (canon.startsWith(cacheRoot) || canon.startsWith(filesRoot)) {
        src
    } else {
        val shareDir = File(context.cacheDir, "share_images").apply { mkdirs() }
        File(shareDir, "share_${System.currentTimeMillis()}.$ext").also { dest ->
            src.copyTo(dest, overwrite = true)
        }
    }
    val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", shareFile)
    Intent(Intent.ACTION_SEND).apply {
        type = mimeType
        putExtra(Intent.EXTRA_STREAM, uri)
        addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
    }
}

internal fun saveImageToGallery(context: Context, imagePath: String): Result<String> = runCatching {
    val src = File(imagePath)
    if (!src.exists() || src.length() == 0L) error("原图文件不存在")
    val ext = src.extension.lowercase().ifBlank { "png" }
    val mimeType = when (ext) {
        "jpg", "jpeg" -> "image/jpeg"
        "webp" -> "image/webp"
        else -> "image/png"
    }
    val fileName = "FamilyAgent_${System.currentTimeMillis()}.$ext"
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
        val values = ContentValues().apply {
            put(MediaStore.Images.Media.DISPLAY_NAME, fileName)
            put(MediaStore.Images.Media.MIME_TYPE, mimeType)
            put(MediaStore.Images.Media.RELATIVE_PATH, "${Environment.DIRECTORY_PICTURES}/FamilyAgent")
            put(MediaStore.Images.Media.IS_PENDING, 1)
        }
        val resolver = context.contentResolver
        val uri = resolver.insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, values)
            ?: error("无法写入系统相册")
        try {
            resolver.openOutputStream(uri)?.use { out ->
                src.inputStream().use { inp -> inp.copyTo(out) }
            } ?: error("无法打开输出流")
            values.clear()
            values.put(MediaStore.Images.Media.IS_PENDING, 0)
            resolver.update(uri, values, null, null)
        } catch (e: Exception) {
            runCatching { resolver.delete(uri, null, null) }
            throw e
        }
        "Pictures/FamilyAgent"
    } else {
        @Suppress("DEPRECATION")
        val pubDir = File(Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_PICTURES), "FamilyAgent")
        val targetDir = if (pubDir.exists() || pubDir.mkdirs()) pubDir else {
            File(context.getExternalFilesDir(Environment.DIRECTORY_PICTURES), "FamilyAgent").apply { mkdirs() }
        }
        val dest = File(targetDir, fileName)
        src.copyTo(dest, overwrite = true)
        MediaScannerConnection.scanFile(context, arrayOf(dest.absolutePath), arrayOf(mimeType), null)
        targetDir.name
    }
}
