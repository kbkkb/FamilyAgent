package com.familyagent.app.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.Request
import okhttp3.RequestBody.Companion.asRequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.io.IOException
import java.net.URLEncoder
import java.security.MessageDigest

data class ConversationItem(
    val id: String,
    val title: String,
    val pinned: Boolean,
    val updatedAt: String
)

data class ChatMessageItem(
    val id: String,
    val role: String, // "user" | "assistant"
    val content: String,
    val mediaSummary: String = "",
    val model: String = "",
    val createdAt: String = ""
)

data class SharedMemoryItem(
    val id: String,
    val category: String,
    val title: String,
    val region: String,
    val content: String,
    val updatedBy: String
)

data class SharedTripItem(
    val id: String,
    val title: String,
    val tripDate: String,
    val origin: String,
    val destination: String,
    val trainOrFlight: String,
    val passengerNote: String,
    val details: String
)

data class MediaAttachment(
    val file: File,
    val mimeType: String,
    val displayName: String
)

data class ClientToolCall(
    val callId: String,
    val name: String,
    val args: JSONObject
)

data class AppUpdateInfo(
    val hasUpdate: Boolean,
    val currentVersion: String,
    val latestVersion: String,
    val publishedAt: String,
    val releaseNotes: String,
    val releaseUrl: String,
    val apkSize: Long,
    val apkSha256: String,
    val downloadPath: String,
    val serverVersion: String,
    val error: String = ""
)

sealed class StreamEvent {
    data class ConversationCreated(val id: String, val title: String) : StreamEvent()
    data class TextDelta(val text: String) : StreamEvent()
    data class Status(val message: String) : StreamEvent()
    data class BudgetWarning(val message: String) : StreamEvent()
    data class ClientToolRequest(
        val turnToken: String,
        val conversationId: String,
        val calls: List<ClientToolCall>
    ) : StreamEvent()
    data class Done(val conversationId: String, val model: String) : StreamEvent()
    data class Error(val message: String) : StreamEvent()
}

class ApiClient(private val store: SessionStore) {
    private val jsonMedia = "application/json; charset=utf-8".toMediaType()

    private fun client(streaming: Boolean = false) = store.load().let { s ->
        HttpClientFactory.build(s.mtlsP12Base64, s.mtlsP12Password, streaming)
    }

    suspend fun redeemInvite(
        serverUrl: String,
        inviteCode: String,
        displayName: String,
        p12Base64: String,
        p12Password: String
    ): AuthSession = withContext(Dispatchers.IO) {
        val base = serverUrl.trim().trimEnd('/')
        val http = HttpClientFactory.build(p12Base64, p12Password, streaming = false)

        val cleanInvite = inviteCode.replace("-", "").replace(" ", "").trim().uppercase()
        val body = JSONObject()
            .put("invite_code", cleanInvite)
            .put("display_name", displayName.trim())
            .put("device_name", store.deviceName())
            .put("device_fingerprint", store.deviceFingerprint())
            .toString()
            .toRequestBody(jsonMedia)

        val req = Request.Builder()
            .url("$base/api/v1/auth/redeem")
            .post(body)
            .build()

        http.newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) {
                throw IOException(extractErr(raw, "绑定失败 (HTTP ${resp.code})"))
            }
            val json = JSONObject(raw)
            val user = json.getJSONObject("user")
            val session = AuthSession(
                serverUrl = base,
                accessToken = json.getString("access_token"),
                refreshToken = json.getString("refresh_token"),
                deviceId = json.getString("device_id"),
                userId = user.getString("id"),
                displayName = user.optString("display_name", displayName),
                role = user.optString("role", "member"),
                mtlsP12Base64 = p12Base64,
                mtlsP12Password = p12Password
            )
            store.save(session)
            session
        }
    }

    suspend fun logout() = withContext(Dispatchers.IO) {
        try {
            authedJsonRequest("POST", "/api/v1/auth/logout", "{}")
        } catch (_: Exception) {
        } finally {
            store.clearSession()
        }
    }

    suspend fun getMe(): JSONObject = withContext(Dispatchers.IO) {
        authedJsonRequest("GET", "/api/v1/me", null)
    }

    suspend fun updateDisplayName(newName: String): String = withContext(Dispatchers.IO) {
        val body = JSONObject().put("display_name", newName.trim()).toString()
        val obj = authedJsonRequest("PATCH", "/api/v1/me", body)
        val updated = obj.optString("display_name", newName.trim())
        store.updateDisplayName(updated)
        updated
    }

    suspend fun renameConversation(id: String, title: String) = withContext(Dispatchers.IO) {
        val body = JSONObject().put("title", title.trim()).toString()
        authedJsonRequest("PATCH", "/api/v1/conversations/$id", body)
    }

    suspend fun listConversations(): List<ConversationItem> = withContext(Dispatchers.IO) {
        val obj = authedJsonRequest("GET", "/api/v1/conversations", null)
        val arr = obj.optJSONArray("items") ?: JSONArray()
        List(arr.length()) { i ->
            val it = arr.getJSONObject(i)
            ConversationItem(
                id = it.getString("id"),
                title = it.optString("title", "新对话"),
                pinned = it.optBoolean("pinned", false),
                updatedAt = it.optString("updated_at", "")
            )
        }
    }

    suspend fun deleteConversation(id: String) = withContext(Dispatchers.IO) {
        authedJsonRequest("DELETE", "/api/v1/conversations/$id", null)
    }

    suspend fun listMessages(convId: String): List<ChatMessageItem> = withContext(Dispatchers.IO) {
        val obj = authedJsonRequest("GET", "/api/v1/conversations/$convId/messages", null)
        val arr = obj.optJSONArray("items") ?: JSONArray()
        List(arr.length()) { i ->
            val it = arr.getJSONObject(i)
            val mediaRaw = it.optString("media_meta_json", "[]")
            val mediaSummary = parseMediaSummary(mediaRaw)
            ChatMessageItem(
                id = it.getString("id"),
                role = it.getString("role"),
                content = it.optString("content", ""),
                mediaSummary = mediaSummary,
                model = it.optString("model", ""),
                createdAt = it.optString("created_at", "")
            )
        }
    }

    suspend fun listMemories(): List<SharedMemoryItem> = withContext(Dispatchers.IO) {
        val obj = authedJsonRequest("GET", "/api/v1/family/memories", null)
        val arr = obj.optJSONArray("items") ?: JSONArray()
        List(arr.length()) { i ->
            val it = arr.getJSONObject(i)
            SharedMemoryItem(
                id = it.getString("id"),
                category = it.optString("category", "note"),
                title = it.optString("title", ""),
                region = it.optString("region", "ALL"),
                content = it.optString("content", ""),
                updatedBy = it.optString("updated_by", "")
            )
        }
    }

    suspend fun upsertMemory(category: String, region: String, title: String, content: String) =
        withContext(Dispatchers.IO) {
            val body = JSONObject()
                .put("category", category)
                .put("region", region)
                .put("title", title.trim())
                .put("content", content.trim())
                .toString()
            authedJsonRequest("POST", "/api/v1/family/memories", body)
        }

    suspend fun deleteMemory(id: String) = withContext(Dispatchers.IO) {
        authedJsonRequest("DELETE", "/api/v1/family/memories/$id", null)
    }

    suspend fun listTrips(): List<SharedTripItem> = withContext(Dispatchers.IO) {
        val obj = authedJsonRequest("GET", "/api/v1/family/trips", null)
        val arr = obj.optJSONArray("items") ?: JSONArray()
        List(arr.length()) { i ->
            val it = arr.getJSONObject(i)
            SharedTripItem(
                id = it.getString("id"),
                title = it.optString("title", ""),
                tripDate = it.optString("trip_date", ""),
                origin = it.optString("origin", ""),
                destination = it.optString("destination", ""),
                trainOrFlight = it.optString("train_or_flight", ""),
                passengerNote = it.optString("passenger_note", ""),
                details = it.optString("details", "")
            )
        }
    }

    suspend fun upsertTrip(
        title: String,
        tripDate: String,
        origin: String,
        destination: String,
        trainOrFlight: String,
        details: String
    ) = withContext(Dispatchers.IO) {
        val body = JSONObject()
            .put("title", title.trim())
            .put("trip_date", tripDate.trim())
            .put("origin", origin.trim())
            .put("destination", destination.trim())
            .put("train_or_flight", trainOrFlight.trim())
            .put("details", details.trim())
            .toString()
        authedJsonRequest("POST", "/api/v1/family/trips", body)
    }

    suspend fun deleteTrip(id: String) = withContext(Dispatchers.IO) {
        authedJsonRequest("DELETE", "/api/v1/family/trips/$id", null)
    }

    suspend fun streamChat(
        conversationId: String?,
        text: String,
        region: String,
        voiceCallMode: Boolean,
        webSearchOnly: Boolean,
        attachments: List<MediaAttachment>,
        onEvent: suspend (StreamEvent) -> Unit
    ) = withContext(Dispatchers.IO) {
        executeStreamWithRefresh(
            buildRequest = { s ->
                val url = "${s.serverUrl}/api/v1/chat/stream"
                val builder = Request.Builder()
                    .url(url)
                    .header("Authorization", "Bearer ${s.accessToken}")
                    .header("Accept", "text/event-stream")

                if (attachments.isEmpty()) {
                    val payload = JSONObject()
                        .put("conversation_id", conversationId ?: "")
                        .put("text", text)
                        .put("region", region)
                        .put("voice_call_mode", voiceCallMode)
                        .put("web_search_only", webSearchOnly)
                        .toString()
                    builder.post(payload.toRequestBody(jsonMedia))
                } else {
                    val mp = MultipartBody.Builder().setType(MultipartBody.FORM)
                        .addFormDataPart("conversation_id", conversationId ?: "")
                        .addFormDataPart("text", text)
                        .addFormDataPart("region", region)
                        .addFormDataPart("voice_call_mode", voiceCallMode.toString())
                        .addFormDataPart("web_search_only", webSearchOnly.toString())
                    for (att in attachments) {
                        mp.addFormDataPart(
                            "media",
                            att.displayName,
                            att.file.asRequestBody(att.mimeType.toMediaType())
                        )
                    }
                    builder.post(mp.build())
                }
                builder.build()
            },
            onEvent = onEvent
        )
    }

    suspend fun submitClientToolResults(
        turnToken: String,
        resultsJson: JSONArray,
        onEvent: suspend (StreamEvent) -> Unit
    ) = withContext(Dispatchers.IO) {
        val payload = JSONObject()
            .put("turn_token", turnToken)
            .put("results", resultsJson)
            .toString()
        executeStreamWithRefresh(
            buildRequest = { s ->
                Request.Builder()
                    .url("${s.serverUrl}/api/v1/chat/tool-result")
                    .header("Authorization", "Bearer ${s.accessToken}")
                    .header("Accept", "text/event-stream")
                    .post(payload.toRequestBody(jsonMedia))
                    .build()
            },
            onEvent = onEvent
        )
    }

    private suspend fun executeStreamWithRefresh(
        buildRequest: (AuthSession) -> Request,
        onEvent: suspend (StreamEvent) -> Unit
    ) {
        var session = store.load()
        if (!session.isPaired) {
            onEvent(StreamEvent.Error("尚未绑定家庭服务器"))
            return
        }
        val http = client(streaming = true)
        var resp = http.newCall(buildRequest(session)).execute()
        if (resp.code == 401) {
            resp.close()
            if (tryRefreshTokens()) {
                session = store.load()
                resp = http.newCall(buildRequest(session)).execute()
            } else {
                onEvent(StreamEvent.Error("登录已过期或设备已被移除，请重新绑定"))
                return
            }
        }
        resp.use { r ->
            if (!r.isSuccessful) {
                val raw = r.body?.string().orEmpty()
                onEvent(StreamEvent.Error(extractErr(raw, "请求失败 (HTTP ${r.code})")))
                return
            }
            val source = r.body?.source() ?: return
            var currentEvent = ""
            while (!source.exhausted()) {
                val line = source.readUtf8Line() ?: break
                when {
                    line.startsWith("event:") -> currentEvent = line.removePrefix("event:").trim()
                    line.startsWith("data:") -> {
                        val data = line.removePrefix("data:").trim()
                        if (data.isNotEmpty()) {
                            dispatchSSE(currentEvent, data, onEvent)
                        }
                    }
                    line.isEmpty() -> currentEvent = ""
                }
            }
        }
    }

    private suspend fun dispatchSSE(event: String, data: String, onEvent: suspend (StreamEvent) -> Unit) {
        val obj = try {
            JSONObject(data)
        } catch (_: Exception) {
            return
        }
        when (event) {
            "conversation" -> onEvent(
                StreamEvent.ConversationCreated(obj.optString("id"), obj.optString("title", "新对话"))
            )
            "delta" -> onEvent(StreamEvent.TextDelta(obj.optString("text")))
            "status", "tool_status" -> onEvent(StreamEvent.Status(obj.optString("message")))
            "budget_warning" -> onEvent(StreamEvent.BudgetWarning(obj.optString("message")))
            "client_tool_request" -> {
                val callsArr = obj.optJSONArray("calls") ?: JSONArray()
                val calls = List(callsArr.length()) { i ->
                    val c = callsArr.getJSONObject(i)
                    ClientToolCall(
                        callId = c.optString("call_id"),
                        name = c.optString("name"),
                        args = c.optJSONObject("args") ?: JSONObject()
                    )
                }
                onEvent(
                    StreamEvent.ClientToolRequest(
                        turnToken = obj.optString("turn_token"),
                        conversationId = obj.optString("conversation_id"),
                        calls = calls
                    )
                )
            }
            "done" -> onEvent(StreamEvent.Done(obj.optString("conversation_id"), obj.optString("model")))
            "error" -> onEvent(StreamEvent.Error(obj.optString("message", "发生未知错误")))
        }
    }

    private fun authedJsonRequest(method: String, path: String, bodyJson: String?): JSONObject {
        var session = store.load()
        if (!session.isPaired) throw IOException("未绑定服务器")
        val http = client(streaming = false)

        fun buildReq(s: AuthSession): Request {
            val b = Request.Builder()
                .url("${s.serverUrl}$path")
                .header("Authorization", "Bearer ${s.accessToken}")
            when (method) {
                "GET" -> b.get()
                "DELETE" -> b.delete()
                "POST" -> b.post((bodyJson ?: "{}").toRequestBody(jsonMedia))
                "PATCH" -> b.patch((bodyJson ?: "{}").toRequestBody(jsonMedia))
            }
            return b.build()
        }

        var resp = http.newCall(buildReq(session)).execute()
        if (resp.code == 401) {
            resp.close()
            if (tryRefreshTokens()) {
                session = store.load()
                resp = http.newCall(buildReq(session)).execute()
            } else {
                throw IOException("会话已失效，请重新绑定")
            }
        }
        resp.use { r ->
            val raw = r.body?.string().orEmpty()
            if (!r.isSuccessful) {
                throw IOException(extractErr(raw, "HTTP ${r.code}"))
            }
            return if (raw.isBlank()) JSONObject() else JSONObject(raw)
        }
    }

    private fun tryRefreshTokens(): Boolean {
        val s = store.load()
        if (s.refreshToken.isBlank() || s.deviceId.isBlank()) return false
        val body = JSONObject()
            .put("device_id", s.deviceId)
            .put("refresh_token", s.refreshToken)
            .toString()
            .toRequestBody(jsonMedia)
        val req = Request.Builder()
            .url("${s.serverUrl}/api/v1/auth/refresh")
            .post(body)
            .build()
        return try {
            client(streaming = false).newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) return false
                val obj = JSONObject(resp.body?.string().orEmpty())
                store.updateTokens(obj.getString("access_token"), obj.getString("refresh_token"))
                true
            }
        } catch (_: Exception) {
            false
        }
    }

    private fun parseMediaSummary(raw: String): String {
        return try {
            val arr = JSONArray(raw)
            if (arr.length() == 0) return ""
            val labels = (0 until arr.length()).map { i ->
                val obj = arr.getJSONObject(i)
                val mime = obj.optString("mime_type", "")
                when {
                    mime.startsWith("image/") -> "📷 图片"
                    mime.startsWith("audio/") -> "🎤 语音"
                    mime.startsWith("video/") -> "🎬 短视频"
                    else -> "📎 附件"
                }
            }
            labels.joinToString(" · ")
        } catch (_: Exception) {
            ""
        }
    }

    private fun extractErr(raw: String, fallback: String): String {
        return try {
            JSONObject(raw).optString("error").ifBlank { fallback }
        } catch (_: Exception) {
            fallback
        }
    }

    suspend fun checkAppUpdate(currentVersion: String, force: Boolean = false): AppUpdateInfo = withContext(Dispatchers.IO) {
        val enc = URLEncoder.encode(currentVersion, "UTF-8")
        val f = if (force) "1" else "0"
        val obj = authedJsonRequest("GET", "/api/v1/app/update-check?current_version=$enc&force=$f", null)
        AppUpdateInfo(
            hasUpdate = obj.optBoolean("has_update", false),
            currentVersion = obj.optString("current_version", currentVersion),
            latestVersion = obj.optString("latest_version", ""),
            publishedAt = obj.optString("published_at", ""),
            releaseNotes = obj.optString("release_notes", ""),
            releaseUrl = obj.optString("release_url", ""),
            apkSize = obj.optLong("apk_size", 0L),
            apkSha256 = obj.optString("apk_sha256", ""),
            downloadPath = obj.optString("download_path", "/api/v1/app/update-apk"),
            serverVersion = obj.optString("server_version", ""),
            error = obj.optString("error", "")
        )
    }

    /**
     * Downloads the release APK via our authenticated self-hosted server relay with HTTP Range incremental
     * resume and local SHA-256 verification so family phones never need a VPN to reach GitHub directly.
     */
    suspend fun downloadUpdateApkIncremental(
        cacheDir: File,
        info: AppUpdateInfo,
        onProgress: (downloadedBytes: Long, totalBytes: Long) -> Unit
    ): File = withContext(Dispatchers.IO) {
        val updatesDir = File(cacheDir, "updates").apply { mkdirs() }
        val safeTag = info.latestVersion.replace(Regex("[^a-zA-Z0-9._-]"), "_").ifBlank { "latest" }
        val finalFile = File(updatesDir, "familyagent-$safeTag.apk")
        val partFile = File(updatesDir, "familyagent-$safeTag.apk.part")

        // Reuse already verified APK without re-downloading
        if (finalFile.exists() && finalFile.length() > 0L) {
            if (info.apkSha256.isBlank() || sha256Hex(finalFile).equals(info.apkSha256, ignoreCase = true)) {
                onProgress(finalFile.length(), finalFile.length())
                return@withContext finalFile
            }
            finalFile.delete()
        }

        var existingBytes = if (partFile.exists() && partFile.length() > 0L) {
            if (info.apkSize > 0L && partFile.length() > info.apkSize) {
                partFile.delete()
                0L
            } else {
                partFile.length()
            }
        } else 0L

        var session = store.load()
        val http = client(streaming = true)
        fun buildReq(s: AuthSession, offset: Long): Request {
            val b = Request.Builder()
                .url("${s.serverUrl}${info.downloadPath}")
                .header("Authorization", "Bearer ${s.accessToken}")
                .get()
            if (offset > 0L) {
                b.header("Range", "bytes=$offset-")
            }
            return b.build()
        }

        var resp = http.newCall(buildReq(session, existingBytes)).execute()
        if (resp.code == 401) {
            resp.close()
            if (tryRefreshTokens()) {
                session = store.load()
                resp = http.newCall(buildReq(session, existingBytes)).execute()
            } else {
                throw IOException("会话已失效，请重新绑定")
            }
        }
        if (resp.code == 416 && existingBytes > 0L) {
            resp.close()
            partFile.delete()
            existingBytes = 0L
            resp = http.newCall(buildReq(session, 0L)).execute()
        }

        resp.use { r ->
            if (!r.isSuccessful && r.code != 206) {
                val errBody = r.body?.string().orEmpty()
                throw IOException(extractErr(errBody, "下载更新失败 (HTTP ${r.code})"))
            }
            val append = r.code == 206 && existingBytes > 0L
            val contentLen = r.body?.contentLength() ?: -1L
            val totalBytes = when {
                append && contentLen > 0 -> existingBytes + contentLen
                contentLen > 0 -> contentLen
                info.apkSize > 0 -> info.apkSize
                else -> 0L
            }
            val expectedSha = info.apkSha256.ifBlank { r.header("X-Checksum-SHA256").orEmpty() }

            var downloaded = if (append) existingBytes else 0L
            onProgress(downloaded, totalBytes)

            val input = r.body?.byteStream() ?: throw IOException("响应体为空")
            FileOutputStream(partFile, append).use { out ->
                val buf = ByteArray(16 * 1024)
                var lastEmit = 0L
                while (true) {
                    val read = input.read(buf)
                    if (read == -1) break
                    out.write(buf, 0, read)
                    downloaded += read
                    val now = System.currentTimeMillis()
                    if (now - lastEmit >= 120L) {
                        lastEmit = now
                        onProgress(downloaded, totalBytes)
                    }
                }
                out.flush()
            }
            onProgress(downloaded, if (totalBytes > 0) totalBytes else downloaded)

            if (expectedSha.isNotBlank()) {
                val actual = sha256Hex(partFile)
                if (!actual.equals(expectedSha, ignoreCase = true)) {
                    partFile.delete()
                    throw IOException("安装包 SHA-256 校验失败，请重试下载")
                }
            }
            if (finalFile.exists()) finalFile.delete()
            if (!partFile.renameTo(finalFile)) {
                throw IOException("保存更新包失败")
            }
            finalFile
        }
    }

    private fun sha256Hex(file: File): String {
        val md = MessageDigest.getInstance("SHA-256")
        FileInputStream(file).use { fis ->
            val buf = ByteArray(16 * 1024)
            while (true) {
                val n = fis.read(buf)
                if (n <= 0) break
                md.update(buf, 0, n)
            }
        }
        return md.digest().joinToString("") { "%02x".format(it) }
    }
}
