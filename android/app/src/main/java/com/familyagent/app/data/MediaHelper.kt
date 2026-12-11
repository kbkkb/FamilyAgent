package com.familyagent.app.data

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.media.MediaMetadataRetriever
import android.media.MediaRecorder
import android.net.Uri
import android.os.Build
import android.provider.OpenableColumns
import androidx.annotation.OptIn
import androidx.core.content.FileProvider
import androidx.media3.common.MediaItem
import androidx.media3.common.util.UnstableApi
import androidx.media3.effect.Presentation
import androidx.media3.transformer.Composition
import androidx.media3.transformer.EditedMediaItem
import androidx.media3.transformer.Effects
import androidx.media3.transformer.ExportException
import androidx.media3.transformer.ExportResult
import androidx.media3.transformer.Transformer
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import java.io.File
import java.io.FileOutputStream
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

class MediaHelper(private val context: Context) {

    fun createCameraImageFile(): Pair<File, Uri> {
        val file = File(context.cacheDir, "cam_${System.currentTimeMillis()}.jpg")
        val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", file)
        return file to uri
    }

    /**
     * Scales an image URI down so its longest edge is <= 1080px and encodes as JPEG (~150-400KB).
     */
    suspend fun compressImage(uri: Uri): MediaAttachment = withContext(Dispatchers.IO) {
        val optsBounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        context.contentResolver.openInputStream(uri)?.use {
            BitmapFactory.decodeStream(it, null, optsBounds)
        }
        val maxEdge = maxOf(optsBounds.outWidth, optsBounds.outHeight).coerceAtLeast(1)
        var sample = 1
        while (maxEdge / (sample * 2) >= 1080) {
            sample *= 2
        }

        val decodeOpts = BitmapFactory.Options().apply { inSampleSize = sample }
        val bmp = context.contentResolver.openInputStream(uri)?.use {
            BitmapFactory.decodeStream(it, null, decodeOpts)
        } ?: throw IllegalArgumentException("无法读取图片")

        val scaled = if (maxOf(bmp.width, bmp.height) > 1080) {
            val ratio = 1080f / maxOf(bmp.width, bmp.height)
            Bitmap.createScaledBitmap(
                bmp,
                (bmp.width * ratio).toInt().coerceAtLeast(1),
                (bmp.height * ratio).toInt().coerceAtLeast(1),
                true
            ).also { if (it != bmp) bmp.recycle() }
        } else {
            bmp
        }

        val outFile = File(context.cacheDir, "img_${System.currentTimeMillis()}.jpg")
        FileOutputStream(outFile).use { fos ->
            scaled.compress(Bitmap.CompressFormat.JPEG, 82, fos)
        }
        scaled.recycle()
        MediaAttachment(file = outFile, mimeType = "image/jpeg", displayName = outFile.name)
    }

    /**
     * Copies a PDF / TXT / MD / CSV document URI into local cache with size guardrail (<= 12MB).
     */
    suspend fun prepareDocument(uri: Uri, maxBytes: Long = 12L * 1024 * 1024): MediaAttachment = withContext(Dispatchers.IO) {
        var name = "document.pdf"
        context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
            if (c.moveToFirst()) {
                val idx = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                if (idx >= 0) {
                    val found = c.getString(idx)
                    if (!found.isNullOrBlank()) name = found
                }
            }
        }
        val detectedMime = context.contentResolver.getType(uri).orEmpty().ifBlank {
            when {
                name.endsWith(".pdf", true) -> "application/pdf"
                name.endsWith(".md", true) -> "text/markdown"
                name.endsWith(".csv", true) -> "text/csv"
                name.endsWith(".json", true) -> "application/json"
                else -> "text/plain"
            }
        }
        val safeName = name.replace(Regex("[^a-zA-Z0-9._\\-\\u4e00-\\u9fa5]"), "_").take(48)
        val outFile = File(context.cacheDir, "doc_${System.currentTimeMillis()}_$safeName")
        var total = 0L
        context.contentResolver.openInputStream(uri)?.use { input ->
            FileOutputStream(outFile).use { out ->
                val buf = ByteArray(16 * 1024)
                while (true) {
                    val n = input.read(buf)
                    if (n <= 0) break
                    total += n
                    if (total > maxBytes) {
                        outFile.delete()
                        throw IllegalArgumentException("文档大小超过 ${maxBytes / (1024 * 1024)} MB 上限")
                    }
                    out.write(buf, 0, n)
                }
            }
        } ?: throw IllegalArgumentException("无法读取所选文档")
        MediaAttachment(file = outFile, mimeType = detectedMime, displayName = name)
    }

    /**
     * Saves a persistent local thumbnail copy of a sent image so chat bubbles can preview it cleanly.
     */
    fun savePersistentThumb(sourceImage: File): String {
        return try {
            val dir = File(context.filesDir, "sent_thumbs").apply { mkdirs() }
            // Keep at most 40 recent thumbnails to keep storage lean
            val existing = dir.listFiles()?.sortedByDescending { it.lastModified() }.orEmpty()
            if (existing.size >= 40) {
                existing.drop(35).forEach { runCatching { it.delete() } }
            }
            val dst = File(dir, "thumb_${System.currentTimeMillis()}.jpg")
            sourceImage.copyTo(dst, overwrite = true)
            dst.absolutePath
        } catch (_: Exception) {
            ""
        }
    }

    /**
     * Validates short video duration (<= maxSeconds) and transcodes to <= 480p MP4 via Media3 Transformer.
     */
    @OptIn(UnstableApi::class)
    suspend fun prepareShortVideo(uri: Uri, maxSeconds: Int = 20, maxBytes: Long = 12L * 1024 * 1024): MediaAttachment {
        val durationMs = withContext(Dispatchers.IO) {
            val mmr = MediaMetadataRetriever()
            try {
                mmr.setDataSource(context, uri)
                mmr.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION)?.toLongOrNull() ?: 0L
            } finally {
                mmr.release()
            }
        }
        if (durationMs > (maxSeconds + 1) * 1000L) {
            throw IllegalArgumentException("短视频请控制在 ${maxSeconds} 秒以内（当前约 ${durationMs / 1000} 秒）")
        }

        val outFile = File(context.cacheDir, "vid_${System.currentTimeMillis()}.mp4")
        try {
            transcodeTo480p(uri, outFile)
            if (outFile.length() > maxBytes) {
                outFile.delete()
                throw IllegalArgumentException("压缩后视频仍超过 ${maxBytes / (1024 * 1024)}MB 上限，请缩短时长")
            }
            return MediaAttachment(file = outFile, mimeType = "video/mp4", displayName = outFile.name)
        } catch (e: Exception) {
            // Fallback: if source video is already small enough, copy directly
            outFile.delete()
            val fallback = File(context.cacheDir, "vid_raw_${System.currentTimeMillis()}.mp4")
            withContext(Dispatchers.IO) {
                context.contentResolver.openInputStream(uri)?.use { input ->
                    FileOutputStream(fallback).use { output -> input.copyTo(output) }
                } ?: throw e
            }
            if (fallback.length() > maxBytes) {
                fallback.delete()
                throw IllegalArgumentException("视频体积超过 ${maxBytes / (1024 * 1024)}MB 且转码失败: ${e.message}")
            }
            return MediaAttachment(file = fallback, mimeType = "video/mp4", displayName = fallback.name)
        }
    }

    @OptIn(UnstableApi::class)
    private suspend fun transcodeTo480p(uri: Uri, outFile: File) = withContext(Dispatchers.Main) {
        suspendCancellableCoroutine<Unit> { cont ->
            val edited = EditedMediaItem.Builder(MediaItem.fromUri(uri))
                .setEffects(Effects(emptyList(), listOf(Presentation.createForHeight(480))))
                .build()

            val transformer = Transformer.Builder(context)
                .addListener(object : Transformer.Listener {
                    override fun onCompleted(composition: Composition, exportResult: ExportResult) {
                        if (cont.isActive) cont.resume(Unit)
                    }

                    override fun onError(
                        composition: Composition,
                        exportResult: ExportResult,
                        exportException: ExportException
                    ) {
                        if (cont.isActive) cont.resumeWithException(exportException)
                    }
                })
                .build()

            cont.invokeOnCancellation { transformer.cancel() }
            transformer.start(edited, outFile.absolutePath)
        }
    }
}

class VoiceNoteRecorder(private val context: Context) {
    private var recorder: MediaRecorder? = null
    private var outputFile: File? = null

    fun start(): File {
        stopAndDiscard()
        val file = File(context.cacheDir, "voice_${System.currentTimeMillis()}.m4a")
        val mr = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            MediaRecorder(context)
        } else {
            @Suppress("DEPRECATION")
            MediaRecorder()
        }
        mr.apply {
            setAudioSource(MediaRecorder.AudioSource.MIC)
            setOutputFormat(MediaRecorder.OutputFormat.MPEG_4)
            setAudioEncoder(MediaRecorder.AudioEncoder.AAC)
            setAudioSamplingRate(16000)
            setAudioEncodingBitRate(32000)
            setAudioChannels(1)
            setMaxDuration(30_000)
            setOutputFile(file.absolutePath)
            prepare()
            start()
        }
        recorder = mr
        outputFile = file
        return file
    }

    fun stopAndGetAttachment(): MediaAttachment? {
        val f = outputFile
        try {
            recorder?.stop()
        } catch (_: Exception) {
            f?.delete()
            release()
            return null
        }
        release()
        if (f == null || !f.exists() || f.length() < 800) {
            f?.delete()
            return null
        }
        return MediaAttachment(file = f, mimeType = "audio/mp4", displayName = f.name)
    }

    fun stopAndDiscard() {
        try {
            recorder?.stop()
        } catch (_: Exception) {
        }
        outputFile?.delete()
        release()
    }

    private fun release() {
        try {
            recorder?.release()
        } catch (_: Exception) {
        }
        recorder = null
        outputFile = null
    }
}
