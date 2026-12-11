package com.familyagent.app.voice

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.content.pm.PackageManager
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CallEnd
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.MicOff
import androidx.compose.material.icons.filled.TouchApp
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import com.familyagent.app.data.MediaAttachment
import com.familyagent.app.ui.ChatViewModel
import com.familyagent.app.ui.theme.GlassCircleButton
import com.familyagent.app.ui.theme.LiquidTokens
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileOutputStream
import java.nio.ByteBuffer
import java.nio.ByteOrder
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.sin
import kotlin.math.sqrt

private enum class CallPhase {
    LISTENING, THINKING, SPEAKING, MUTED
}

/**
 * Mode B Hands-Free Voice Conversation styled with midnight obsidian-aurora Apple Liquid Glass aesthetics.
 */
@Composable
fun VoiceCallScreen(
    vm: ChatViewModel,
    onHangUp: () -> Unit
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val uiState by vm.state.collectAsState()

    var hasAudioPerm by remember {
        mutableStateOf(
            ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED
        )
    }
    var phase by remember { mutableStateOf(CallPhase.LISTENING) }
    var amplitude by remember { mutableFloatStateOf(0f) }
    var subtitle by remember { mutableStateOf("请直接开口说话，说完停顿一秒会自动发送") }
    var listenJob by remember { mutableStateOf<Job?>(null) }

    val permLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { ok ->
        hasAudioPerm = ok
    }

    fun startListeningLoop() {
        if (!hasAudioPerm) return
        listenJob?.cancel()
        vm.stopSpeaking()
        phase = CallPhase.LISTENING
        listenJob = scope.launch {
            val prefs = uiState.prefs
            val wavFile = recordOneUtteranceWithVad(
                context = context,
                speechThreshold = prefs.vadThreshold,
                silenceStopMs = prefs.vadPauseMs,
                onLevel = { lvl -> amplitude = lvl }
            )
            amplitude = 0f
            if (wavFile == null || !isActive) return@launch

            phase = CallPhase.THINKING
            subtitle = "正在听懂并查询中..."
            var firstSentence = true
            var spokeAny = false

            vm.sendMessage(
                text = "",
                extraAttachments = listOf(
                    MediaAttachment(file = wavFile, mimeType = "audio/wav", displayName = wavFile.name)
                ),
                voiceCallMode = true,
                onVoiceSentence = { sentence ->
                    phase = CallPhase.SPEAKING
                    spokeAny = true
                    vm.speakText(sentence, flush = firstSentence, isFinal = false)
                    firstSentence = false
                },
                onVoiceTurnDone = { fullText ->
                    if (fullText.isNotBlank()) {
                        subtitle = fullText
                    }
                    if (spokeAny) {
                        vm.speakText("。", flush = false, isFinal = true) {
                            scope.launch(Dispatchers.Main) {
                                if (phase != CallPhase.MUTED) {
                                    startListeningLoop()
                                }
                            }
                        }
                    } else if (fullText.isNotBlank()) {
                        phase = CallPhase.SPEAKING
                        vm.speakText(fullText, flush = true, isFinal = true) {
                            scope.launch(Dispatchers.Main) {
                                if (phase != CallPhase.MUTED) {
                                    startListeningLoop()
                                }
                            }
                        }
                    } else {
                        if (phase != CallPhase.MUTED) {
                            startListeningLoop()
                        }
                    }
                }
            )
        }
    }

    LaunchedEffect(hasAudioPerm) {
        if (!hasAudioPerm) {
            permLauncher.launch(Manifest.permission.RECORD_AUDIO)
        } else {
            startListeningLoop()
        }
    }

    DisposableEffect(Unit) {
        onDispose {
            listenJob?.cancel()
            vm.stopStreaming()
            vm.stopSpeaking()
        }
    }

    val liveAssistantText = uiState.messages.lastOrNull { it.role == "assistant" }?.content.orEmpty()
    val shownSubtitle = if (phase == CallPhase.THINKING || phase == CallPhase.SPEAKING) {
        liveAssistantText.ifBlank { uiState.statusBanner ?: subtitle }
    } else {
        subtitle
    }

    val infinite = rememberInfiniteTransition(label = "liquidOrb")
    val driftAngle by infinite.animateFloat(
        initialValue = 0f,
        targetValue = (2f * PI).toFloat(),
        animationSpec = infiniteRepeatable(tween(7500, easing = LinearEasing), RepeatMode.Restart),
        label = "drift"
    )
    val breath by infinite.animateFloat(
        initialValue = 0.96f,
        targetValue = 1.04f,
        animationSpec = infiniteRepeatable(tween(2400), RepeatMode.Reverse),
        label = "breath"
    )
    val smoothAmp by animateFloatAsState(
        targetValue = amplitude.coerceIn(0f, 1f),
        animationSpec = tween(110),
        label = "amp"
    )

    val dotColor = when (phase) {
        CallPhase.LISTENING -> LiquidTokens.NightMintDot
        CallPhase.THINKING -> Color(0xFFFBBF24)
        CallPhase.SPEAKING -> Color(0xFF38BDF8)
        CallPhase.MUTED -> Color(0xFF94A3B8)
    }

    Box(modifier = Modifier.fillMaxSize()) {
        // Midnight obsidian-sapphire aurora backdrop
        Canvas(modifier = Modifier.fillMaxSize()) {
            drawRect(
                Brush.linearGradient(
                    colors = listOf(Color(0xFF0A1020), LiquidTokens.NightBase, Color(0xFF07131E)),
                    start = Offset.Zero,
                    end = Offset(size.width, size.height)
                )
            )
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(LiquidTokens.NightAurora.copy(alpha = 0.58f), Color.Transparent),
                    center = Offset(size.width * 0.78f, size.height * 0.28f),
                    radius = size.maxDimension * 0.52f
                ),
                radius = size.maxDimension * 0.52f,
                center = Offset(size.width * 0.78f, size.height * 0.28f)
            )
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(Color(0xFF1D3E78).copy(alpha = 0.36f), Color.Transparent),
                    center = Offset(size.width * 0.22f, size.height * 0.62f),
                    radius = size.maxDimension * 0.45f
                ),
                radius = size.maxDimension * 0.45f,
                center = Offset(size.width * 0.22f, size.height * 0.62f)
            )
        }

        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
                .padding(horizontal = 24.dp, vertical = 28.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.SpaceBetween
        ) {
            // Top frosted status capsule pill
            Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                val pillShape = RoundedCornerShape(999.dp)
                Row(
                    modifier = Modifier
                        .clip(pillShape)
                        .background(LiquidTokens.NightGlassFill)
                        .border(1.dp, LiquidTokens.NightGlassRim, pillShape)
                        .padding(horizontal = 18.dp, vertical = 9.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Box(modifier = Modifier.size(8.dp).clip(CircleShape).background(dotColor))
                    Text(
                        text = when (phase) {
                            CallPhase.LISTENING -> "语音通话中 · 正在聆听"
                            CallPhase.THINKING -> "正在思考中…"
                            CallPhase.SPEAKING -> "正在播报中"
                            CallPhase.MUTED -> "已静音"
                        },
                        fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = Color(0xFFF1F5F9)
                    )
                }
                Text(
                    text = if (phase == CallPhase.LISTENING) "支持普通话 / 粤语 · 说完自动发送"
                    else if (phase == CallPhase.SPEAKING) "点击下方打断键可随时插话"
                    else "FamilyAgent 免提语音",
                    style = MaterialTheme.typography.bodySmall,
                    color = Color(0xFF94A3B8)
                )
            }

            // Multi-layered refractive Liquid Glass sphere
            Box(modifier = Modifier.size(276.dp), contentAlignment = Alignment.Center) {
                RefractiveGlassOrb(
                    phase = phase,
                    scale = breath + smoothAmp * 0.16f,
                    angle = driftAngle,
                    modifier = Modifier.fillMaxSize()
                )
            }

            // Frosted translucent dark glass subtitle caption sheet
            val captionShape = RoundedCornerShape(24.dp)
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(132.dp)
                    .clip(captionShape)
                    .background(
                        Brush.verticalGradient(
                            listOf(Color.White.copy(alpha = 0.12f), Color.White.copy(alpha = 0.06f))
                        )
                    )
                    .border(
                        1.dp,
                        Brush.verticalGradient(listOf(Color.White.copy(alpha = 0.34f), Color.White.copy(alpha = 0.10f))),
                        captionShape
                    )
                    .padding(horizontal = 20.dp, vertical = 16.dp)
                    .verticalScroll(rememberScrollState()),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = shownSubtitle,
                    fontSize = 16.sp,
                    lineHeight = 24.sp,
                    color = Color(0xFFF1F5F9),
                    textAlign = TextAlign.Center
                )
            }

            // 3 floating circular translucent glass call buttons
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceEvenly,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    GlassCircleButton(
                        onClick = {
                            if (phase == CallPhase.MUTED) {
                                startListeningLoop()
                            } else {
                                listenJob?.cancel()
                                vm.stopSpeaking()
                                phase = CallPhase.MUTED
                            }
                        },
                        size = 64.dp,
                        dark = true
                    ) {
                        Icon(
                            if (phase == CallPhase.MUTED) Icons.Default.MicOff else Icons.Default.Mic,
                            contentDescription = "静音切换",
                            modifier = Modifier.size(26.dp)
                        )
                    }
                    Text(if (phase == CallPhase.MUTED) "取消静音" else "静音", color = Color(0xFFCBD5E1), fontSize = 12.5.sp)
                }

                Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    GlassCircleButton(
                        onClick = {
                            vm.stopStreaming()
                            vm.stopSpeaking()
                            startListeningLoop()
                        },
                        size = 68.dp,
                        dark = true
                    ) {
                        Icon(Icons.Default.TouchApp, contentDescription = "打断重说", modifier = Modifier.size(27.dp))
                    }
                    Text("打断重说", color = Color(0xFFCBD5E1), fontSize = 12.5.sp)
                }

                Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    GlassCircleButton(
                        onClick = {
                            listenJob?.cancel()
                            vm.stopStreaming()
                            vm.stopSpeaking()
                            onHangUp()
                        },
                        size = 64.dp,
                        accentBrush = Brush.linearGradient(listOf(LiquidTokens.CoralStart, LiquidTokens.CoralEnd)),
                        contentTint = Color.White
                    ) {
                        Icon(Icons.Default.CallEnd, contentDescription = "挂断", modifier = Modifier.size(27.dp))
                    }
                    Text("挂断", color = Color(0xFFFCA5A5), fontSize = 12.5.sp)
                }
            }
        }
    }
}

@Composable
private fun RefractiveGlassOrb(
    phase: CallPhase,
    scale: Float,
    angle: Float,
    modifier: Modifier = Modifier
) {
    val primaryGlow = when (phase) {
        CallPhase.LISTENING -> Color(0xFF38BDF8)
        CallPhase.THINKING -> Color(0xFFF59E0B)
        CallPhase.SPEAKING -> Color(0xFF2DD4BF)
        CallPhase.MUTED -> Color(0xFF64748B)
    }
    val secondaryGlow = when (phase) {
        CallPhase.LISTENING -> Color(0xFF6366F1)
        CallPhase.THINKING -> Color(0xFF38BDF8)
        CallPhase.SPEAKING -> Color(0xFF3B82F6)
        CallPhase.MUTED -> Color(0xFF334155)
    }
    Canvas(modifier = modifier) {
        val c = Offset(size.width / 2f, size.height / 2f)
        val r = (size.minDimension * 0.36f) * scale

        // Outer soft luminous aurora halo
        drawCircle(
            brush = Brush.radialGradient(
                colors = listOf(primaryGlow.copy(alpha = 0.34f), primaryGlow.copy(alpha = 0.08f), Color.Transparent),
                center = c,
                radius = r * 1.48f
            ),
            radius = r * 1.48f,
            center = c
        )

        // Core translucent refractive body
        drawCircle(
            brush = Brush.radialGradient(
                colors = listOf(
                    Color(0xFFE0F7FF).copy(alpha = 0.24f),
                    primaryGlow.copy(alpha = 0.30f),
                    secondaryGlow.copy(alpha = 0.26f),
                    Color(0xFF0A1D32).copy(alpha = 0.55f)
                ),
                center = Offset(c.x - r * 0.22f, c.y - r * 0.26f),
                radius = r * 1.15f
            ),
            radius = r,
            center = c
        )

        // Drifting caustic lobe 1
        val lobe1 = Offset(c.x + cos(angle) * r * 0.28f, c.y + sin(angle) * r * 0.24f)
        drawCircle(
            brush = Brush.radialGradient(
                colors = listOf(Color(0xFFA5F3FC).copy(alpha = 0.42f), Color.Transparent),
                center = lobe1,
                radius = r * 0.72f
            ),
            radius = r * 0.72f,
            center = lobe1
        )

        // Drifting caustic lobe 2
        val lobe2 = Offset(c.x - cos(angle * 0.8f) * r * 0.26f, c.y + sin(angle * 0.9f) * r * 0.28f)
        drawCircle(
            brush = Brush.radialGradient(
                colors = listOf(secondaryGlow.copy(alpha = 0.46f), Color.Transparent),
                center = lobe2,
                radius = r * 0.68f
            ),
            radius = r * 0.68f,
            center = lobe2
        )

        // Top-left bright specular reflection spot
        val spec = Offset(c.x - r * 0.30f, c.y - r * 0.32f)
        drawCircle(
            brush = Brush.radialGradient(
                colors = listOf(Color.White.copy(alpha = 0.58f), Color.Transparent),
                center = spec,
                radius = r * 0.48f
            ),
            radius = r * 0.48f,
            center = spec
        )

        // Dual offset crisp Fresnel specular glass rim rings
        drawCircle(
            brush = Brush.linearGradient(
                colors = listOf(
                    Color.White.copy(alpha = 0.88f),
                    primaryGlow.copy(alpha = 0.42f),
                    Color.White.copy(alpha = 0.62f)
                ),
                start = Offset(c.x - r, c.y - r),
                end = Offset(c.x + r, c.y + r)
            ),
            radius = r,
            center = c,
            style = Stroke(width = 2.6.dp.toPx())
        )
        drawCircle(
            brush = Brush.linearGradient(
                colors = listOf(
                    Color.White.copy(alpha = 0.48f),
                    Color.Transparent,
                    Color(0xFFBAE6FD).copy(alpha = 0.52f)
                ),
                start = Offset(c.x + r * 0.6f, c.y - r),
                end = Offset(c.x - r * 0.6f, c.y + r)
            ),
            radius = r * 0.88f,
            center = Offset(c.x + cos(angle) * 4f, c.y + sin(angle) * 4f),
            style = Stroke(width = 1.4.dp.toPx())
        )
    }
}

@SuppressLint("MissingPermission")
private suspend fun recordOneUtteranceWithVad(
    context: Context,
    speechThreshold: Double = 950.0,
    silenceStopMs: Long = 1400L,
    onLevel: (Float) -> Unit
): File? = withContext(Dispatchers.IO) {
    val sampleRate = 16000
    val minBuf = AudioRecord.getMinBufferSize(
        sampleRate,
        AudioFormat.CHANNEL_IN_MONO,
        AudioFormat.ENCODING_PCM_16BIT
    ).coerceAtLeast(3200)

    val recorder = AudioRecord(
        MediaRecorder.AudioSource.VOICE_RECOGNITION,
        sampleRate,
        AudioFormat.CHANNEL_IN_MONO,
        AudioFormat.ENCODING_PCM_16BIT,
        minBuf * 2
    )
    if (recorder.state != AudioRecord.STATE_INITIALIZED) {
        recorder.release()
        return@withContext null
    }

    val pcmOut = ByteArrayOutputStream()
    val shortBuf = ShortArray(1600)
    val preRoll = ArrayDeque<ByteArray>()

    var speechStarted = false
    var speechStartMs = 0L
    var lastVoiceMs = 0L
    val maxUtteranceMs = 25_000L

    try {
        recorder.startRecording()
        while (isActive) {
            val read = recorder.read(shortBuf, 0, shortBuf.size)
            if (read <= 0) continue

            var sumSq = 0.0
            val chunkBytes = ByteArray(read * 2)
            for (i in 0 until read) {
                val s = shortBuf[i].toInt()
                sumSq += (s * s).toDouble()
                chunkBytes[i * 2] = (s and 0xFF).toByte()
                chunkBytes[i * 2 + 1] = ((s ushr 8) and 0xFF).toByte()
            }
            val rms = sqrt(sumSq / read)
            withContext(Dispatchers.Main) {
                onLevel((rms / 4500.0).toFloat().coerceIn(0f, 1f))
            }

            val now = System.currentTimeMillis()
            if (!speechStarted) {
                preRoll.addLast(chunkBytes)
                if (preRoll.size > 4) preRoll.removeFirst()
                if (rms >= speechThreshold) {
                    speechStarted = true
                    speechStartMs = now
                    lastVoiceMs = now
                    preRoll.forEach { pcmOut.write(it) }
                    preRoll.clear()
                }
            } else {
                pcmOut.write(chunkBytes)
                if (rms >= speechThreshold * 0.7) {
                    lastVoiceMs = now
                }
                val silentFor = now - lastVoiceMs
                val spokenFor = now - speechStartMs
                if (silentFor >= silenceStopMs || spokenFor >= maxUtteranceMs) {
                    break
                }
            }
        }
    } finally {
        runCatching { recorder.stop() }
        recorder.release()
    }

    val pcmBytes = pcmOut.toByteArray()
    if (!speechStarted || pcmBytes.size < sampleRate) {
        return@withContext null
    }
    val outFile = File(context.cacheDir, "call_${System.currentTimeMillis()}.wav")
    writeWavFile(outFile, pcmBytes, sampleRate, channels = 1, bitsPerSample = 16)
    outFile
}

private fun writeWavFile(file: File, pcm: ByteArray, sampleRate: Int, channels: Int, bitsPerSample: Int) {
    val byteRate = sampleRate * channels * bitsPerSample / 8
    val header = ByteBuffer.allocate(44).order(ByteOrder.LITTLE_ENDIAN).apply {
        put("RIFF".toByteArray())
        putInt(36 + pcm.size)
        put("WAVE".toByteArray())
        put("fmt ".toByteArray())
        putInt(16)
        putShort(1.toShort())
        putShort(channels.toShort())
        putInt(sampleRate)
        putInt(byteRate)
        putShort((channels * bitsPerSample / 8).toShort())
        putShort(bitsPerSample.toShort())
        put("data".toByteArray())
        putInt(pcm.size)
    }.array()

    FileOutputStream(file).use { fos ->
        fos.write(header)
        fos.write(pcm)
    }
}
