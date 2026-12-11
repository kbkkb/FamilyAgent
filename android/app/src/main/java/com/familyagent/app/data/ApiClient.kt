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
    val localImagePath: String = "",
    val remoteImagePath: String = "",
    val savedMemoryId: String = "",
    val savedMemoryTitle: String = "",
    val model: String = "",
    val createdAt: String = ""
)

data class UpcomingReminderItem(
    val tripId: String,
    val title: String,
    val tripDate: String,
    val daysUntil: Int,
    val origin: String,
    val destination: String,
    val trainOrFlight: String,
    val details: String,
    val weatherSummary: String
)

data class TransitStopItem(
    val stopId: String,
    val provider: String,
    val name: String,
    val lat: Double = 0.0,
    val lng: Double = 0.0,
    val distanceM: Int = 0,
    val city: String = "",
    val routesPreview: List<String> = emptyList()
)

data class TransitEtaItem(
    val minutes: Int,
    val etaTime: String,
    val stopsAway: Int,
    val remark: String,
    val isRealtime: Boolean
)

data class TransitArrivalRoute(
    val route: String,
    val company: String,
    val provider: String,
    val direction: String,
    val serviceType: String,
    val origin: String,
    val destination: String,
    val startTime: String,
    val endTime: String,
    val fare: String,
    val stopSeq: Int,
    val etas: List<TransitEtaItem>
)

data class TransitRouteSummary(
    val provider: String,
    val company: String,
    val route: String,
    val direction: String,
    val serviceType: String,
    val origin: String,
    val destination: String,
    val city: String,
    val startTime: String,
    val endTime: String,
    val fare: String
)

data class TransitRouteStopPoint(
    val seq: Int,
    val stopId: String,
    val name: String,
    val lat: Double,
    val lng: Double,
    val nextEtaMin: Int,
    val nextEtaText: String,
    val busApproaching: Boolean
)

data class TransitNearbyResult(
    val region: String,
    val city: String,
    val provider: String,
    val realtimeSupported: Boolean,
    val notice: String,
    val stops: List<TransitStopItem>
)

data class TransitStopArrivalsResult(
    val stopId: String,
    val stopName: String,
    val provider: String,
    val city: String,
    val realtimeSupported: Boolean,
    val updatedAt: String,
    val notice: String,
    val arrivals: List<TransitArrivalRoute>
)

data class TransitSearchResult(
    val query: String,
    val city: String,
    val provider: String,
    val notice: String,
    val stops: List<TransitStopItem>,
    val routes: List<TransitRouteSummary>
)

data class TransitRouteDetailResult(
    val provider: String,
    val company: String,
    val route: String,
    val direction: String,
    val oppositeDirection: String,
    val serviceType: String,
    val origin: String,
    val destination: String,
    val city: String,
    val startTime: String,
    val endTime: String,
    val fare: String,
    val realtimeSupported: Boolean,
    val updatedAt: String,
    val notice: String,
    val stops: List<TransitRouteStopPoint>
)

data class TransitFavoriteItem(
    val id: String,
    val kind: String, // stop | route_stop | route
    val provider: String,
    val city: String,
    val stopId: String,
    val stopName: String,
    val route: String,
    val direction: String,
    val serviceType: String,
    val destination: String,
    val label: String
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

data class InviteCodeItem(
    val code: String,
    val displayNameHint: String,
    val role: String,
    val targetUserId: String = "",
    val targetUserName: String = "",
    val expiresAt: String,
    val usedBy: String,
    val createdAt: String
)

data class FamilyMemberItem(
    val id: String,
    val displayName: String,
    val role: String,
    val canInvite: Boolean,
    val canEditFamily: Boolean,
    val isPrimaryAdmin: Boolean,
    val disabled: Boolean,
    val createdAt: String
)

data class FamilyDeviceItem(
    val id: String,
    val userId: String,
    val userDisplayName: String,
    val deviceName: String,
    val lastIp: String,
    val lastSeenAt: String,
    val revokedAt: String
)

data class UsageTotalsData(
    val requests: Int = 0,
    val promptTokens: Long = 0L,
    val outputTokens: Long = 0L,
    val totalTokens: Long = 0L,
    val imageRequests: Int = 0,
    val ttsChars: Long = 0L,
    val estimatedUsd: Double = 0.0
)

data class ModelUsageBreakdownItem(
    val model: String,
    val kind: String,
    val providerName: String,
    val requests: Int,
    val promptTokens: Long,
    val outputTokens: Long,
    val estimatedUsd: Double,
    val lastUsedAt: String
)

data class MemberUsageItem(
    val userId: String,
    val displayName: String,
    val requests: Int,
    val promptTokens: Long,
    val outputTokens: Long,
    val estimatedUsd: Double
)

data class DailyUsageItem(
    val day: String,
    val requests: Int,
    val promptTokens: Long,
    val outputTokens: Long,
    val estimatedUsd: Double
)

data class UsageLogEntryItem(
    val id: Long,
    val createdAt: String,
    val userId: String,
    val userDisplayName: String,
    val conversationId: String,
    val conversationTitle: String,
    val kind: String,
    val providerName: String,
    val model: String,
    val promptTokens: Int,
    val outputTokens: Int,
    val estimatedUsd: Double
)

data class UsageMemberOption(
    val id: String,
    val displayName: String,
    val role: String
)

data class UsageReportResponse(
    val canViewAll: Boolean = false,
    val members: List<UsageMemberOption> = emptyList(),
    val totals: UsageTotalsData = UsageTotalsData(),
    val byModel: List<ModelUsageBreakdownItem> = emptyList(),
    val byUser: List<MemberUsageItem> = emptyList(),
    val byDay: List<DailyUsageItem> = emptyList(),
    val availableModels: List<String> = emptyList(),
    val items: List<UsageLogEntryItem> = emptyList(),
    val totalCount: Int = 0,
    val limit: Int = 40,
    val offset: Int = 0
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
    data class MemorySaved(val id: String, val title: String, val content: String) : StreamEvent()
    data class ImageGenerated(val id: String, val url: String, val model: String = "") : StreamEvent()
    data class ClientToolRequest(
        val turnToken: String,
        val conversationId: String,
        val calls: List<ClientToolCall>
    ) : StreamEvent()
    data class Done(val conversationId: String, val model: String) : StreamEvent()
    data class Error(val message: String) : StreamEvent()
}

class AuthInvalidException(val statusCode: Int, message: String) : IOException(message)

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
                canInvite = user.optBoolean("can_invite", user.optString("role", "member") == "admin"),
                canEditFamily = user.optBoolean("can_edit_family", true),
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
            val remoteImg = parseGeneratedImagePath(mediaRaw)
            ChatMessageItem(
                id = it.getString("id"),
                role = it.getString("role"),
                content = it.optString("content", ""),
                mediaSummary = if (remoteImg.isNotBlank()) "" else mediaSummary,
                remoteImagePath = remoteImg,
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

    // --- Mobile Invite Issuance & Family Member Permissions ---

    suspend fun listFamilyInvites(): List<InviteCodeItem> = withContext(Dispatchers.IO) {
        val obj = authedJsonRequest("GET", "/api/v1/family/invites", null)
        val arr = obj.optJSONArray("items") ?: JSONArray()
        List(arr.length()) { i ->
            val it = arr.getJSONObject(i)
            InviteCodeItem(
                code = it.optString("code"),
                displayNameHint = it.optString("display_name_hint"),
                role = it.optString("role", "member"),
                targetUserId = it.optString("target_user_id"),
                targetUserName = it.optString("target_user_name"),
                expiresAt = it.optString("expires_at"),
                usedBy = it.optString("used_by"),
                createdAt = it.optString("created_at")
            )
        }
    }

    suspend fun createFamilyInvite(
        displayNameHint: String,
        role: String,
        ttlMinutes: Int,
        targetUserId: String = ""
    ): InviteCodeItem =
        withContext(Dispatchers.IO) {
            val bodyObj = JSONObject()
                .put("display_name_hint", displayNameHint.trim())
                .put("role", role)
                .put("ttl_minutes", ttlMinutes)
            if (targetUserId.isNotBlank()) {
                bodyObj.put("target_user_id", targetUserId.trim())
            }
            val it = authedJsonRequest("POST", "/api/v1/family/invites", bodyObj.toString())
            InviteCodeItem(
                code = it.optString("code"),
                displayNameHint = it.optString("display_name_hint"),
                role = it.optString("role", role),
                targetUserId = it.optString("target_user_id"),
                targetUserName = it.optString("target_user_name"),
                expiresAt = it.optString("expires_at"),
                usedBy = it.optString("used_by"),
                createdAt = it.optString("created_at")
            )
        }

    suspend fun revokeFamilyInvite(code: String) = withContext(Dispatchers.IO) {
        authedJsonRequest("DELETE", "/api/v1/family/invites/${enc(code)}", null)
    }

    suspend fun listFamilyMembers(): List<FamilyMemberItem> = withContext(Dispatchers.IO) {
        val obj = authedJsonRequest("GET", "/api/v1/family/members", null)
        val arr = obj.optJSONArray("items") ?: JSONArray()
        List(arr.length()) { i ->
            val it = arr.getJSONObject(i)
            FamilyMemberItem(
                id = it.optString("id"),
                displayName = it.optString("display_name"),
                role = it.optString("role", "member"),
                canInvite = it.optBoolean("can_invite", false),
                canEditFamily = it.optBoolean("can_edit_family", true),
                isPrimaryAdmin = it.optBoolean("is_primary_admin", false),
                disabled = it.optBoolean("disabled", false),
                createdAt = it.optString("created_at")
            )
        }
    }

    suspend fun updateFamilyMemberPermissions(
        userId: String,
        role: String? = null,
        canInvite: Boolean? = null,
        canEditFamily: Boolean? = null,
        disabled: Boolean? = null
    ) = withContext(Dispatchers.IO) {
        val body = JSONObject()
        if (role != null) body.put("role", role)
        if (canInvite != null) body.put("can_invite", canInvite)
        if (canEditFamily != null) body.put("can_edit_family", canEditFamily)
        if (disabled != null) body.put("disabled", disabled)
        authedJsonRequest("PATCH", "/api/v1/family/members/${enc(userId)}", body.toString())
    }

    suspend fun listFamilyDevices(): List<FamilyDeviceItem> = withContext(Dispatchers.IO) {
        val obj = authedJsonRequest("GET", "/api/v1/family/devices", null)
        val arr = obj.optJSONArray("items") ?: JSONArray()
        List(arr.length()) { i ->
            val it = arr.getJSONObject(i)
            FamilyDeviceItem(
                id = it.optString("id"),
                userId = it.optString("user_id"),
                userDisplayName = it.optString("user_display_name"),
                deviceName = it.optString("device_name"),
                lastIp = it.optString("last_ip"),
                lastSeenAt = it.optString("last_seen_at"),
                revokedAt = it.optString("revoked_at")
            )
        }
    }

    suspend fun revokeFamilyDevice(deviceId: String) = withContext(Dispatchers.IO) {
        authedJsonRequest("POST", "/api/v1/family/devices/${enc(deviceId)}/revoke", "{}")
    }

    suspend fun deleteFamilyMember(userId: String) = withContext(Dispatchers.IO) {
        authedJsonRequest("DELETE", "/api/v1/family/members/${enc(userId)}", null)
    }

    suspend fun deleteFamilyDevice(deviceId: String) = withContext(Dispatchers.IO) {
        authedJsonRequest("DELETE", "/api/v1/family/devices/${enc(deviceId)}", null)
    }

    suspend fun fetchUpcomingReminders(): List<UpcomingReminderItem> = withContext(Dispatchers.IO) {
        val obj = authedJsonRequest("GET", "/api/v1/reminders/upcoming", null)
        val arr = obj.optJSONArray("items") ?: JSONArray()
        List(arr.length()) { i ->
            val it = arr.getJSONObject(i)
            UpcomingReminderItem(
                tripId = it.optString("trip_id"),
                title = it.optString("title"),
                tripDate = it.optString("trip_date"),
                daysUntil = it.optInt("days_until", 0),
                origin = it.optString("origin"),
                destination = it.optString("destination"),
                trainOrFlight = it.optString("train_or_flight"),
                details = it.optString("details"),
                weatherSummary = it.optString("weather_summary")
            )
        }
    }

    /**
     * Fetches lifelike MP3 speech from the optional server Cloud TTS proxy.
     * Returns null when unconfigured (HTTP 501) or unreachable so caller falls back to local Android TTS cleanly.
     */
    suspend fun fetchCloudTtsAudio(cacheDir: File, text: String, speed: Float): File? = withContext(Dispatchers.IO) {
        var session = store.load()
        if (!session.isPaired) return@withContext null
        val payload = JSONObject()
            .put("text", text)
            .put("speed", speed.toDouble().coerceIn(0.5, 2.0))
            .toString()
        val http = client(streaming = false)

        fun buildReq(s: AuthSession): Request = Request.Builder()
            .url("${s.serverUrl}/api/v1/tts")
            .header("Authorization", "Bearer ${s.accessToken}")
            .post(payload.toRequestBody(jsonMedia))
            .build()

        try {
            var resp = http.newCall(buildReq(session)).execute()
            if (resp.code == 401) {
                resp.close()
                if (!tryRefreshTokens()) return@withContext null
                session = store.load()
                resp = http.newCall(buildReq(session)).execute()
            }
            resp.use { r ->
                if (!r.isSuccessful) return@withContext null
                val bytes = r.body?.bytes() ?: return@withContext null
                if (bytes.size < 256) return@withContext null
                val out = File(cacheDir, "tts_${System.currentTimeMillis()}.mp3")
                out.writeBytes(bytes)
                out
            }
        } catch (_: Exception) {
            null
        }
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
                throw AuthInvalidException(401, "设备已被移除或登录已失效，请使用换机重登码或邀请码重新绑定")
            }
        }
        resp.use { r ->
            if (!r.isSuccessful) {
                val raw = r.body?.string().orEmpty()
                val errMsg = extractErr(raw, "请求失败 (HTTP ${r.code})")
                if (r.code == 401) {
                    throw AuthInvalidException(401, "设备已被移除或登录已失效，请重新绑定")
                }
                if (r.code == 403 && errMsg.contains("account disabled", ignoreCase = true)) {
                    throw AuthInvalidException(403, "该成员账号已被管理员禁用，请联系家庭管理员恢复后再登录")
                }
                onEvent(StreamEvent.Error(errMsg))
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
            "memory_saved" -> onEvent(
                StreamEvent.MemorySaved(
                    id = obj.optString("id"),
                    title = obj.optString("title"),
                    content = obj.optString("content")
                )
            )
            "image_generated" -> onEvent(
                StreamEvent.ImageGenerated(
                    id = obj.optString("id"),
                    url = obj.optString("url"),
                    model = obj.optString("model")
                )
            )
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
                throw AuthInvalidException(401, "设备已被移除或登录已失效，请使用换机重登码或邀请码重新绑定")
            }
        }
        resp.use { r ->
            val raw = r.body?.string().orEmpty()
            if (!r.isSuccessful) {
                val errMsg = extractErr(raw, "HTTP ${r.code}")
                if (r.code == 401) {
                    throw AuthInvalidException(401, "设备已被移除或登录已失效，请重新绑定")
                }
                if (r.code == 403 && errMsg.contains("account disabled", ignoreCase = true)) {
                    throw AuthInvalidException(403, "该成员账号已被管理员禁用，请联系家庭管理员恢复后再登录")
                }
                throw IOException(errMsg)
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

    suspend fun downloadGeneratedImage(remotePath: String, cacheDir: File): String? = withContext(Dispatchers.IO) {
        val clean = remotePath.trim()
        if (!clean.startsWith("/api/v1/generated/")) return@withContext null
        val fileName = clean.substringAfterLast('/').replace(Regex("[^a-zA-Z0-9._-]"), "")
        if (fileName.isBlank()) return@withContext null
        val dir = File(cacheDir, "gen_images").apply { mkdirs() }
        val target = File(dir, fileName)
        if (target.exists() && target.length() > 0L) return@withContext target.absolutePath

        var session = store.load()
        if (session.serverUrl.isBlank() || session.accessToken.isBlank()) return@withContext null
        val http = client(streaming = false)
        fun buildReq(serverUrl: String, accessToken: String) = Request.Builder()
            .url("$serverUrl$clean")
            .header("Authorization", "Bearer $accessToken")
            .get()
            .build()
        var resp = http.newCall(buildReq(session.serverUrl, session.accessToken)).execute()
        if (resp.code == 401) {
            resp.close()
            if (!tryRefreshTokens()) return@withContext null
            session = store.load()
            resp = http.newCall(buildReq(session.serverUrl, session.accessToken)).execute()
        }
        resp.use { r ->
            if (!r.isSuccessful) return@withContext null
            val bytes = r.body?.bytes() ?: return@withContext null
            if (bytes.isEmpty()) return@withContext null
            val tmp = File(dir, "$fileName.tmp")
            FileOutputStream(tmp).use { it.write(bytes) }
            if (!tmp.renameTo(target)) {
                tmp.copyTo(target, overwrite = true)
                tmp.delete()
            }
            target.absolutePath
        }
    }

    private fun parseGeneratedImagePath(raw: String): String {
        return try {
            val arr = JSONArray(raw)
            for (i in 0 until arr.length()) {
                val obj = arr.getJSONObject(i)
                val kind = obj.optString("kind")
                if (kind == "generated_image" || kind == "user_image") {
                    val u = obj.optString("url", "").trim()
                    if (u.startsWith("/api/v1/generated/")) return u
                }
            }
            ""
        } catch (_: Exception) {
            ""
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
                    mime == "application/pdf" || mime.startsWith("text/") || mime == "application/json" -> "📄 文档"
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

    // --- Bus Dashboard APIs ---

    private fun enc(v: String): String = URLEncoder.encode(v, "UTF-8")

    private fun parseTransitStop(o: JSONObject): TransitStopItem {
        val rp = o.optJSONArray("routes_preview") ?: JSONArray()
        val preview = List(rp.length()) { i -> rp.optString(i) }.filter { it.isNotBlank() }
        return TransitStopItem(
            stopId = o.optString("stop_id"),
            provider = o.optString("provider"),
            name = o.optString("name"),
            lat = o.optDouble("lat", 0.0),
            lng = o.optDouble("lng", 0.0),
            distanceM = o.optInt("distance_m", 0),
            city = o.optString("city"),
            routesPreview = preview
        )
    }

    suspend fun fetchNearbyBusStops(
        lat: Double,
        lng: Double,
        city: String = "",
        provider: String = "auto"
    ): TransitNearbyResult = withContext(Dispatchers.IO) {
        val path = "/api/v1/transit/nearby?lat=$lat&lng=$lng&city=${enc(city)}&provider=${enc(provider)}"
        val obj = authedJsonRequest("GET", path, null)
        val arr = obj.optJSONArray("stops") ?: JSONArray()
        TransitNearbyResult(
            region = obj.optString("region"),
            city = obj.optString("city"),
            provider = obj.optString("provider"),
            realtimeSupported = obj.optBoolean("realtime_supported", false),
            notice = obj.optString("notice"),
            stops = List(arr.length()) { i -> parseTransitStop(arr.getJSONObject(i)) }
        )
    }

    suspend fun fetchBusStopArrivals(
        provider: String,
        stopId: String,
        stopName: String,
        city: String,
        routesHint: List<String> = emptyList()
    ): TransitStopArrivalsResult = withContext(Dispatchers.IO) {
        val routesCsv = routesHint.joinToString(",")
        val path = "/api/v1/transit/stop-arrivals?provider=${enc(provider)}&stop_id=${enc(stopId)}&stop_name=${enc(stopName)}&city=${enc(city)}&routes=${enc(routesCsv)}"
        val obj = authedJsonRequest("GET", path, null)
        val arr = obj.optJSONArray("arrivals") ?: JSONArray()
        val arrivals = List(arr.length()) { i ->
            val a = arr.getJSONObject(i)
            val eArr = a.optJSONArray("etas") ?: JSONArray()
            val etas = List(eArr.length()) { j ->
                val e = eArr.getJSONObject(j)
                TransitEtaItem(
                    minutes = e.optInt("minutes", -1),
                    etaTime = e.optString("eta_time"),
                    stopsAway = e.optInt("stops_away", -1),
                    remark = e.optString("remark"),
                    isRealtime = e.optBoolean("is_realtime", false)
                )
            }
            TransitArrivalRoute(
                route = a.optString("route"),
                company = a.optString("company"),
                provider = a.optString("provider", provider),
                direction = a.optString("direction", "O"),
                serviceType = a.optString("service_type", "1"),
                origin = a.optString("origin"),
                destination = a.optString("destination"),
                startTime = a.optString("start_time"),
                endTime = a.optString("end_time"),
                fare = a.optString("fare"),
                stopSeq = a.optInt("stop_seq", 0),
                etas = etas
            )
        }
        TransitStopArrivalsResult(
            stopId = obj.optString("stop_id", stopId),
            stopName = obj.optString("stop_name", stopName),
            provider = obj.optString("provider", provider),
            city = obj.optString("city", city),
            realtimeSupported = obj.optBoolean("realtime_supported", false),
            updatedAt = obj.optString("updated_at"),
            notice = obj.optString("notice"),
            arrivals = arrivals
        )
    }

    suspend fun searchBus(
        query: String,
        city: String,
        lat: Double,
        lng: Double,
        provider: String = "auto"
    ): TransitSearchResult = withContext(Dispatchers.IO) {
        val path = "/api/v1/transit/search?q=${enc(query)}&city=${enc(city)}&lat=$lat&lng=$lng&provider=${enc(provider)}"
        val obj = authedJsonRequest("GET", path, null)
        val sArr = obj.optJSONArray("stops") ?: JSONArray()
        val rArr = obj.optJSONArray("routes") ?: JSONArray()
        TransitSearchResult(
            query = obj.optString("query", query),
            city = obj.optString("city", city),
            provider = obj.optString("provider", provider),
            notice = obj.optString("notice"),
            stops = List(sArr.length()) { i -> parseTransitStop(sArr.getJSONObject(i)) },
            routes = List(rArr.length()) { i ->
                val r = rArr.getJSONObject(i)
                TransitRouteSummary(
                    provider = r.optString("provider"),
                    company = r.optString("company"),
                    route = r.optString("route"),
                    direction = r.optString("direction", "O"),
                    serviceType = r.optString("service_type", "1"),
                    origin = r.optString("origin"),
                    destination = r.optString("destination"),
                    city = r.optString("city", city),
                    startTime = r.optString("start_time"),
                    endTime = r.optString("end_time"),
                    fare = r.optString("fare")
                )
            }
        )
    }

    suspend fun fetchBusRouteDetail(
        provider: String,
        route: String,
        direction: String = "O",
        serviceType: String = "1",
        city: String = ""
    ): TransitRouteDetailResult = withContext(Dispatchers.IO) {
        val path = "/api/v1/transit/route-detail?provider=${enc(provider)}&route=${enc(route)}&direction=${enc(direction)}&service_type=${enc(serviceType)}&city=${enc(city)}"
        val obj = authedJsonRequest("GET", path, null)
        val stArr = obj.optJSONArray("stops") ?: JSONArray()
        TransitRouteDetailResult(
            provider = obj.optString("provider", provider),
            company = obj.optString("company"),
            route = obj.optString("route", route),
            direction = obj.optString("direction", direction),
            oppositeDirection = obj.optString("opposite_direction"),
            serviceType = obj.optString("service_type", serviceType),
            origin = obj.optString("origin"),
            destination = obj.optString("destination"),
            city = obj.optString("city", city),
            startTime = obj.optString("start_time"),
            endTime = obj.optString("end_time"),
            fare = obj.optString("fare"),
            realtimeSupported = obj.optBoolean("realtime_supported", false),
            updatedAt = obj.optString("updated_at"),
            notice = obj.optString("notice"),
            stops = List(stArr.length()) { i ->
                val st = stArr.getJSONObject(i)
                TransitRouteStopPoint(
                    seq = st.optInt("seq", i + 1),
                    stopId = st.optString("stop_id"),
                    name = st.optString("name"),
                    lat = st.optDouble("lat", 0.0),
                    lng = st.optDouble("lng", 0.0),
                    nextEtaMin = st.optInt("next_eta_min", -1),
                    nextEtaText = st.optString("next_eta_text"),
                    busApproaching = st.optBoolean("bus_approaching", false)
                )
            }
        )
    }

    suspend fun listTransitFavorites(): List<TransitFavoriteItem> = withContext(Dispatchers.IO) {
        val obj = authedJsonRequest("GET", "/api/v1/transit/favorites", null)
        val arr = obj.optJSONArray("items") ?: JSONArray()
        List(arr.length()) { i ->
            val f = arr.getJSONObject(i)
            TransitFavoriteItem(
                id = f.optString("id"),
                kind = f.optString("kind", "stop"),
                provider = f.optString("provider"),
                city = f.optString("city"),
                stopId = f.optString("stop_id"),
                stopName = f.optString("stop_name"),
                route = f.optString("route"),
                direction = f.optString("direction"),
                serviceType = f.optString("service_type", "1"),
                destination = f.optString("destination"),
                label = f.optString("label")
            )
        }
    }

    suspend fun saveTransitFavorite(
        kind: String,
        provider: String,
        city: String,
        stopId: String,
        stopName: String,
        route: String = "",
        direction: String = "",
        serviceType: String = "1",
        destination: String = "",
        label: String = ""
    ) = withContext(Dispatchers.IO) {
        val body = JSONObject()
            .put("kind", kind)
            .put("provider", provider)
            .put("city", city)
            .put("stop_id", stopId)
            .put("stop_name", stopName)
            .put("route", route)
            .put("direction", direction)
            .put("service_type", serviceType)
            .put("destination", destination)
            .put("label", label)
            .toString()
        authedJsonRequest("POST", "/api/v1/transit/favorites", body)
    }

    suspend fun deleteTransitFavorite(id: String) = withContext(Dispatchers.IO) {
        authedJsonRequest("DELETE", "/api/v1/transit/favorites/$id", null)
    }

    suspend fun fetchUsageReport(
        fromDate: String = "",
        toDate: String = "",
        userId: String = "",
        model: String = "",
        kind: String = "",
        tzOffsetMin: Int = 0,
        limit: Int = 40,
        offset: Int = 0
    ): UsageReportResponse = withContext(Dispatchers.IO) {
        val qs = buildString {
            append("/api/v1/usage?tz_offset_min=").append(tzOffsetMin)
            append("&limit=").append(limit)
            append("&offset=").append(offset)
            if (fromDate.isNotBlank()) append("&from=").append(enc(fromDate))
            if (toDate.isNotBlank()) append("&to=").append(enc(toDate))
            if (userId.isNotBlank()) append("&user_id=").append(enc(userId))
            if (model.isNotBlank()) append("&model=").append(enc(model))
            if (kind.isNotBlank()) append("&kind=").append(enc(kind))
        }
        val obj = authedJsonRequest("GET", qs, null)
        val tObj = obj.optJSONObject("totals") ?: JSONObject()
        val mArr = obj.optJSONArray("members") ?: JSONArray()
        val bmArr = obj.optJSONArray("by_model") ?: JSONArray()
        val buArr = obj.optJSONArray("by_user") ?: JSONArray()
        val bdArr = obj.optJSONArray("by_day") ?: JSONArray()
        val amArr = obj.optJSONArray("available_models") ?: JSONArray()
        val iArr = obj.optJSONArray("items") ?: JSONArray()

        UsageReportResponse(
            canViewAll = obj.optBoolean("can_view_all", false),
            members = List(mArr.length()) { i ->
                val x = mArr.getJSONObject(i)
                UsageMemberOption(
                    id = x.optString("id"),
                    displayName = x.optString("display_name"),
                    role = x.optString("role", "member")
                )
            },
            totals = UsageTotalsData(
                requests = tObj.optInt("requests", 0),
                promptTokens = tObj.optLong("prompt_tokens", 0L),
                outputTokens = tObj.optLong("output_tokens", 0L),
                totalTokens = tObj.optLong("total_tokens", 0L),
                imageRequests = tObj.optInt("image_requests", 0),
                ttsChars = tObj.optLong("tts_chars", 0L),
                estimatedUsd = tObj.optDouble("estimated_usd", 0.0)
            ),
            byModel = List(bmArr.length()) { i ->
                val x = bmArr.getJSONObject(i)
                ModelUsageBreakdownItem(
                    model = x.optString("model"),
                    kind = x.optString("kind", "chat"),
                    providerName = x.optString("provider_name"),
                    requests = x.optInt("requests", 0),
                    promptTokens = x.optLong("prompt_tokens", 0L),
                    outputTokens = x.optLong("output_tokens", 0L),
                    estimatedUsd = x.optDouble("estimated_usd", 0.0),
                    lastUsedAt = x.optString("last_used_at")
                )
            },
            byUser = List(buArr.length()) { i ->
                val x = buArr.getJSONObject(i)
                MemberUsageItem(
                    userId = x.optString("user_id"),
                    displayName = x.optString("display_name"),
                    requests = x.optInt("requests", 0),
                    promptTokens = x.optLong("prompt_tokens", 0L),
                    outputTokens = x.optLong("output_tokens", 0L),
                    estimatedUsd = x.optDouble("estimated_usd", 0.0)
                )
            },
            byDay = List(bdArr.length()) { i ->
                val x = bdArr.getJSONObject(i)
                DailyUsageItem(
                    day = x.optString("day"),
                    requests = x.optInt("requests", 0),
                    promptTokens = x.optLong("prompt_tokens", 0L),
                    outputTokens = x.optLong("output_tokens", 0L),
                    estimatedUsd = x.optDouble("estimated_usd", 0.0)
                )
            },
            availableModels = List(amArr.length()) { i -> amArr.optString(i) }.filter { it.isNotBlank() },
            items = List(iArr.length()) { i ->
                val x = iArr.getJSONObject(i)
                UsageLogEntryItem(
                    id = x.optLong("id", 0L),
                    createdAt = x.optString("created_at"),
                    userId = x.optString("user_id"),
                    userDisplayName = x.optString("user_display_name"),
                    conversationId = x.optString("conversation_id"),
                    conversationTitle = x.optString("conversation_title"),
                    kind = x.optString("kind", "chat"),
                    providerName = x.optString("provider_name"),
                    model = x.optString("model"),
                    promptTokens = x.optInt("prompt_tokens", 0),
                    outputTokens = x.optInt("output_tokens", 0),
                    estimatedUsd = x.optDouble("estimated_usd", 0.0)
                )
            },
            totalCount = obj.optInt("total_count", 0),
            limit = obj.optInt("limit", limit),
            offset = obj.optInt("offset", offset)
        )
    }
}
