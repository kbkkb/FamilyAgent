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
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CallEnd
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.MicOff
import androidx.compose.material.icons.filled.TouchApp
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import com.familyagent.app.data.MediaAttachment
import com.familyagent.app.ui.ChatViewModel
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
import kotlin.math.sqrt

private enum class CallPhase {
    LISTENING, THINKING, SPEAKING, MUTED
}

/**
 * Mode B Hands-Free Voice Conversation:
 * On-device energy VAD detects speech start & ~1.4s pause -> sends lightweight 16kHz WAV to Gemini Flash
 * -> streams sentences to Android TTS while muted (zero echo feedback) -> auto-resumes listening.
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
                        // Enqueue an empty final marker via a brief pause or wait for last chunk completion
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

    val orbSize by animateDpAsState(
        targetValue = (130 + (amplitude * 60f).coerceIn(0f, 60f)).dp,
        label = "orb"
    )

    Surface(
        modifier = Modifier.fillMaxSize(),
        color = Color(0xFF0F172A),
        contentColor = Color.White
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = 24.dp, vertical = 40.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.SpaceBetween
        ) {
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                Text(
                    text = "FamilyAgent 语音通话",
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.Bold,
                    color = Color.White
                )
                Spacer(Modifier.height(6.dp))
                Text(
                    text = when (phase) {
                        CallPhase.LISTENING -> "正在聆听…（支持普通话/粤语）"
                        CallPhase.THINKING -> uiState.statusBanner ?: "思考中…"
                        CallPhase.SPEAKING -> "正在播报…（点下方按钮可随时打断）"
                        CallPhase.MUTED -> "已静音，点击麦克风继续"
                    },
                    style = MaterialTheme.typography.bodyMedium,
                    color = Color(0xFF94A3B8)
                )
            }

            Box(
                modifier = Modifier.size(200.dp),
                contentAlignment = Alignment.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(orbSize)
                        .clip(CircleShape)
                        .background(
                            when (phase) {
                                CallPhase.LISTENING -> Color(0xFF2563EB)
                                CallPhase.THINKING -> Color(0xFFD97706)
                                CallPhase.SPEAKING -> Color(0xFF0D9488)
                                CallPhase.MUTED -> Color(0xFF475569)
                            }
                        ),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = if (phase == CallPhase.MUTED) Icons.Default.MicOff else Icons.Default.Mic,
                        contentDescription = null,
                        tint = Color.White,
                        modifier = Modifier.size(48.dp)
                    )
                }
            }

            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(150.dp)
                    .verticalScroll(rememberScrollState()),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = shownSubtitle,
                    style = MaterialTheme.typography.titleMedium,
                    color = Color(0xFFE2E8F0),
                    textAlign = TextAlign.Center
                )
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceEvenly,
                verticalAlignment = Alignment.CenterVertically
            ) {
                // Mute / Unmute
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    FilledIconButton(
                        onClick = {
                            if (phase == CallPhase.MUTED) {
                                startListeningLoop()
                            } else {
                                listenJob?.cancel()
                                vm.stopSpeaking()
                                phase = CallPhase.MUTED
                            }
                        },
                        modifier = Modifier.size(62.dp),
                        colors = IconButtonDefaults.filledIconButtonColors(containerColor = Color(0xFF334155))
                    ) {
                        Icon(
                            if (phase == CallPhase.MUTED) Icons.Default.MicOff else Icons.Default.Mic,
                            contentDescription = "静音切换",
                            tint = Color.White
                        )
                    }
                    Spacer(Modifier.height(6.dp))
                    Text(if (phase == CallPhase.MUTED) "取消静音" else "静音", color = Color(0xFFCBD5E1), style = MaterialTheme.typography.labelMedium)
                }

                // Interrupt & Speak Now
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    FilledIconButton(
                        onClick = {
                            vm.stopStreaming()
                            vm.stopSpeaking()
                            startListeningLoop()
                        },
                        modifier = Modifier.size(68.dp),
                        colors = IconButtonDefaults.filledIconButtonColors(containerColor = Color(0xFF2563EB))
                    ) {
                        Icon(Icons.Default.TouchApp, contentDescription = "打断并说话", tint = Color.White)
                    }
                    Spacer(Modifier.height(6.dp))
                    Text("打断重说", color = Color(0xFFCBD5E1), style = MaterialTheme.typography.labelMedium)
                }

                // Hang Up
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    FilledIconButton(
                        onClick = {
                            listenJob?.cancel()
                            vm.stopStreaming()
                            vm.stopSpeaking()
                            onHangUp()
                        },
                        modifier = Modifier.size(62.dp),
                        colors = IconButtonDefaults.filledIconButtonColors(containerColor = Color(0xFFDC2626))
                    ) {
                        Icon(Icons.Default.CallEnd, contentDescription = "挂断", tint = Color.White)
                    }
                    Spacer(Modifier.height(6.dp))
                    Text("挂断", color = Color(0xFFFCA5A5), style = MaterialTheme.typography.labelMedium)
                }
            }
        }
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
    val shortBuf = ShortArray(1600) // ~100ms chunks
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
                if (preRoll.size > 4) preRoll.removeFirst() // keep ~400ms pre-roll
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
    if (!speechStarted || pcmBytes.size < sampleRate) { // < 0.5s speech ignored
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
        putShort(1.toShort()) // PCM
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
