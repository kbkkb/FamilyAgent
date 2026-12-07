package com.familyagent.app.ui

import android.app.Application
import android.net.Uri
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.familyagent.app.BuildConfig
import com.familyagent.app.data.ApiClient
import com.familyagent.app.data.AppUpdateInfo
import com.familyagent.app.data.AuthSession
import com.familyagent.app.data.ChatMessageItem
import com.familyagent.app.data.ConversationItem
import com.familyagent.app.data.MediaAttachment
import com.familyagent.app.data.MediaHelper
import com.familyagent.app.data.SessionStore
import com.familyagent.app.data.SharedMemoryItem
import com.familyagent.app.data.SharedTripItem
import com.familyagent.app.data.StreamEvent
import com.familyagent.app.data.UserPreferences
import com.familyagent.app.tools.ClientToolExecutor
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.time.Instant
import java.util.Locale

data class UiState(
    val session: AuthSession = AuthSession("", "", "", "", "", "", "member"),
    val prefs: UserPreferences = UserPreferences(),
    val isPairingBusy: Boolean = false,
    val pairingError: String? = null,
    val activeProvider: String = "",
    val activeModel: String = "",
    val serverVersion: String = "",
    val updateInfo: AppUpdateInfo? = null,
    val isCheckingUpdate: Boolean = false,
    val isDownloadingUpdate: Boolean = false,
    val updateDownloadPercent: Int = 0,
    val updateDownloadLabel: String = "",
    val updateBannerDismissed: Boolean = false,
    val monthlyUsedUSD: Double = 0.0,
    val monthlyHardUSD: Double = 0.0,
    val maxVideoSeconds: Int = 20,
    val regionMode: String = "AUTO", // AUTO | OFF
    val webSearchOnly: Boolean = false,
    val conversations: List<ConversationItem> = emptyList(),
    val currentConvId: String? = null,
    val currentConvTitle: String = "新对话",
    val messages: List<ChatMessageItem> = emptyList(),
    val pendingAttachments: List<MediaAttachment> = emptyList(),
    val isStreaming: Boolean = false,
    val statusBanner: String? = null,
    val budgetWarning: String? = null,
    val errorToast: String? = null,
    val memories: List<SharedMemoryItem> = emptyList(),
    val trips: List<SharedTripItem> = emptyList(),
    val isSpeaking: Boolean = false
)

class ChatViewModel(app: Application) : AndroidViewModel(app) {
    val store = SessionStore(app)
    val api = ApiClient(store)
    val mediaHelper = MediaHelper(app)
    val toolExecutor = ClientToolExecutor(app)

    private val _state = MutableStateFlow(
        UiState(
            session = store.load(),
            prefs = store.loadPrefs(),
            regionMode = store.getRegionMode()
        )
    )
    val state: StateFlow<UiState> = _state.asStateFlow()

    private var streamJob: Job? = null
    private var didInitialUpdateCheck = false
    private var tts: TextToSpeech? = null
    @Volatile
    private var ttsReady = false
    private var onTtsIdleCallback: (() -> Unit)? = null

    init {
        initTts()
        if (_state.value.session.isPaired) {
            refreshAll()
        }
    }

    private fun initTts() {
        tts = TextToSpeech(getApplication()) { status ->
            if (status == TextToSpeech.SUCCESS) {
                val res = tts?.setLanguage(Locale.SIMPLIFIED_CHINESE)
                ttsReady = res != TextToSpeech.LANG_MISSING_DATA && res != TextToSpeech.LANG_NOT_SUPPORTED
                tts?.setSpeechRate(_state.value.prefs.ttsSpeechRate)
                tts?.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
                    override fun onStart(utteranceId: String?) {
                        _state.update { it.copy(isSpeaking = true) }
                    }

                    override fun onDone(utteranceId: String?) {
                        _state.update { it.copy(isSpeaking = false) }
                        if (utteranceId == "final_utterance") {
                            onTtsIdleCallback?.invoke()
                        }
                    }

                    @Deprecated("Deprecated in Java")
                    override fun onError(utteranceId: String?) {
                        _state.update { it.copy(isSpeaking = false) }
                    }
                })
            }
        }
    }

    fun updatePrefs(newPrefs: UserPreferences) {
        store.savePrefs(newPrefs)
        tts?.setSpeechRate(newPrefs.ttsSpeechRate)
        _state.update { it.copy(prefs = newPrefs) }
    }

    fun updateNickname(newName: String) {
        viewModelScope.launch {
            runCatching { api.updateDisplayName(newName) }
                .onSuccess { updated ->
                    _state.update { it.copy(session = it.session.copy(displayName = updated)) }
                }
                .onFailure { e ->
                    _state.update { it.copy(errorToast = e.message) }
                }
        }
    }

    fun clearLocalMediaCache(): Long {
        val dir = getApplication<Application>().cacheDir
        var bytes = 0L
        dir.listFiles()?.forEach { f ->
            if (f.isFile) {
                bytes += f.length()
                runCatching { f.delete() }
            }
        }
        return bytes / 1024L
    }

    fun speakText(text: String, flush: Boolean = true, isFinal: Boolean = false, onFinished: (() -> Unit)? = null) {
        if (!ttsReady || text.isBlank()) {
            if (isFinal) onFinished?.invoke()
            return
        }
        val clean = text
            .replace(Regex("[#*`>_~]"), "")
            .replace(Regex("\\[(.*?)]\\(.*?\\)"), "$1")
            .trim()
        if (clean.isBlank()) {
            if (isFinal) onFinished?.invoke()
            return
        }
        if (onFinished != null) {
            onTtsIdleCallback = onFinished
        }
        tts?.setSpeechRate(_state.value.prefs.ttsSpeechRate)
        val mode = if (flush) TextToSpeech.QUEUE_FLUSH else TextToSpeech.QUEUE_ADD
        val uid = if (isFinal) "final_utterance" else "chunk_${System.currentTimeMillis()}"
        tts?.speak(clean, mode, null, uid)
    }

    fun stopSpeaking() {
        onTtsIdleCallback = null
        tts?.stop()
        _state.update { it.copy(isSpeaking = false) }
    }

    fun pairWithServer(
        serverUrl: String,
        inviteCode: String,
        displayName: String,
        p12Base64: String,
        p12Password: String
    ) {
        viewModelScope.launch {
            _state.update { it.copy(isPairingBusy = true, pairingError = null) }
            try {
                val session = api.redeemInvite(serverUrl, inviteCode, displayName, p12Base64, p12Password)
                _state.update { it.copy(session = session, isPairingBusy = false, pairingError = null) }
                refreshAll()
            } catch (e: Exception) {
                _state.update { it.copy(isPairingBusy = false, pairingError = e.message ?: "连接失败") }
            }
        }
    }

    fun logout() {
        stopSpeaking()
        streamJob?.cancel()
        viewModelScope.launch {
            api.logout()
            _state.value = UiState(
                session = store.load(),
                prefs = store.loadPrefs(),
                regionMode = store.getRegionMode()
            )
        }
    }

    fun refreshAll() {
        viewModelScope.launch {
            runCatching { api.getMe() }
                .onSuccess { me ->
                    val b = me.optJSONObject("budget")
                    val serverName = me.optString("display_name", "")
                    if (serverName.isNotBlank()) store.updateDisplayName(serverName)
                    _state.update { st ->
                        st.copy(
                            session = if (serverName.isNotBlank()) st.session.copy(displayName = serverName) else st.session,
                            activeProvider = me.optString("active_provider", st.activeProvider),
                            activeModel = me.optString("active_model", st.activeModel),
                            serverVersion = me.optString("server_version", st.serverVersion),
                            maxVideoSeconds = me.optInt("max_video_seconds", 20),
                            monthlyUsedUSD = b?.optDouble("monthly_used_usd", 0.0) ?: st.monthlyUsedUSD,
                            monthlyHardUSD = b?.optDouble("monthly_hard_usd", 0.0) ?: st.monthlyHardUSD
                        )
                    }
                }
            refreshConversations()
            if (!didInitialUpdateCheck) {
                didInitialUpdateCheck = true
                checkForUpdates(force = false, silent = true)
            }
        }
    }

    fun checkForUpdates(force: Boolean = true, silent: Boolean = false) {
        if (_state.value.isCheckingUpdate) return
        viewModelScope.launch {
            _state.update { it.copy(isCheckingUpdate = true) }
            runCatching { api.checkAppUpdate(BuildConfig.VERSION_NAME, force) }
                .onSuccess { info ->
                    _state.update { st ->
                        st.copy(
                            isCheckingUpdate = false,
                            updateInfo = info,
                            serverVersion = info.serverVersion.ifBlank { st.serverVersion },
                            updateBannerDismissed = if (force) false else st.updateBannerDismissed,
                            errorToast = when {
                                silent -> st.errorToast
                                info.error.isNotBlank() -> info.error
                                !info.hasUpdate -> "当前已是最新版本 (v${BuildConfig.VERSION_NAME})"
                                else -> "发现新版本 ${info.latestVersion}"
                            }
                        )
                    }
                }
                .onFailure { e ->
                    _state.update { st ->
                        st.copy(
                            isCheckingUpdate = false,
                            errorToast = if (silent) st.errorToast else (e.message ?: "检查更新失败")
                        )
                    }
                }
        }
    }

    fun dismissUpdateBanner() {
        _state.update { it.copy(updateBannerDismissed = true) }
    }

    fun downloadUpdateApk(onReadyToInstall: (java.io.File) -> Unit) {
        val info = _state.value.updateInfo ?: return
        if (_state.value.isDownloadingUpdate) return
        viewModelScope.launch {
            _state.update {
                it.copy(
                    isDownloadingUpdate = true,
                    updateDownloadPercent = 0,
                    updateDownloadLabel = "正在连接服务器拉取安装包（支持断点续传）…"
                )
            }
            runCatching {
                val cacheDir = getApplication<Application>().cacheDir
                api.downloadUpdateApkIncremental(cacheDir, info) { dl, total ->
                    val pct = if (total > 0) ((dl * 100L) / total).toInt().coerceIn(0, 100) else 0
                    val dlMb = dl / 1048576.0
                    val label = if (total > 0) {
                        "正在下载 %d%% (%.2f / %.2f MB)".format(pct, dlMb, total / 1048576.0)
                    } else {
                        "已下载 %.2f MB".format(dlMb)
                    }
                    _state.update { st ->
                        st.copy(updateDownloadPercent = pct, updateDownloadLabel = label)
                    }
                }
            }.onSuccess { apkFile ->
                _state.update {
                    it.copy(
                        isDownloadingUpdate = false,
                        updateDownloadPercent = 100,
                        updateDownloadLabel = "下载并 SHA-256 校验通过，准备安装"
                    )
                }
                onReadyToInstall(apkFile)
            }.onFailure { e ->
                _state.update {
                    it.copy(
                        isDownloadingUpdate = false,
                        updateDownloadLabel = "",
                        errorToast = e.message ?: "下载失败（已保留断点，点击可继续）"
                    )
                }
            }
        }
    }

    fun refreshConversations() {
        viewModelScope.launch {
            runCatching { api.listConversations() }
                .onSuccess { convs ->
                    _state.update { st ->
                        val activeTitle = convs.firstOrNull { it.id == st.currentConvId }?.title
                            ?: if (st.currentConvId == null) "新对话" else st.currentConvTitle
                        st.copy(conversations = convs, currentConvTitle = activeTitle)
                    }
                }
        }
    }

    fun selectConversation(convId: String) {
        streamJob?.cancel()
        val foundTitle = _state.value.conversations.firstOrNull { it.id == convId }?.title ?: "历史对话"
        viewModelScope.launch {
            _state.update {
                it.copy(
                    currentConvId = convId,
                    currentConvTitle = foundTitle,
                    isStreaming = false,
                    statusBanner = "加载历史记录中..."
                )
            }
            runCatching { api.listMessages(convId) }
                .onSuccess { msgs ->
                    _state.update { it.copy(messages = msgs, statusBanner = null) }
                }
                .onFailure { e ->
                    _state.update { it.copy(statusBanner = null, errorToast = e.message) }
                }
        }
    }

    fun startNewConversation() {
        streamJob?.cancel()
        stopSpeaking()
        _state.update {
            it.copy(
                currentConvId = null,
                currentConvTitle = "新对话",
                messages = emptyList(),
                isStreaming = false,
                statusBanner = null
            )
        }
    }

    fun renameConversation(convId: String, newTitle: String) {
        if (newTitle.isBlank()) return
        viewModelScope.launch {
            runCatching { api.renameConversation(convId, newTitle) }
                .onSuccess { refreshConversations() }
                .onFailure { e -> _state.update { it.copy(errorToast = e.message) } }
        }
    }

    fun deleteConversation(convId: String) {
        viewModelScope.launch {
            runCatching { api.deleteConversation(convId) }
                .onSuccess {
                    if (_state.value.currentConvId == convId) {
                        startNewConversation()
                    }
                    refreshConversations()
                }
                .onFailure { e -> _state.update { it.copy(errorToast = e.message) } }
        }
    }

    fun setLocationEnabled(enabled: Boolean) {
        val next = if (enabled) "AUTO" else "OFF"
        store.setRegionMode(next)
        _state.update { it.copy(regionMode = next) }
    }

    fun cycleRegionMode() {
        setLocationEnabled(_state.value.regionMode == "OFF")
    }

    fun effectiveRegion(): String {
        return if (_state.value.regionMode == "OFF") "" else toolExecutor.detectCoarseLocationLabel()
    }

    fun toggleWebSearchOnly() {
        _state.update { it.copy(webSearchOnly = !it.webSearchOnly) }
    }

    fun addImageUri(uri: Uri) {
        viewModelScope.launch {
            _state.update { it.copy(statusBanner = "正在压缩图片...") }
            runCatching { mediaHelper.compressImage(uri) }
                .onSuccess { att ->
                    _state.update { it.copy(pendingAttachments = it.pendingAttachments + att, statusBanner = null) }
                }
                .onFailure { e ->
                    _state.update { it.copy(statusBanner = null, errorToast = e.message) }
                }
        }
    }

    fun addVideoUri(uri: Uri) {
        viewModelScope.launch {
            _state.update { it.copy(statusBanner = "正在将短视频压至 480p...") }
            runCatching { mediaHelper.prepareShortVideo(uri, maxSeconds = _state.value.maxVideoSeconds) }
                .onSuccess { att ->
                    _state.update { it.copy(pendingAttachments = it.pendingAttachments + att, statusBanner = null) }
                }
                .onFailure { e ->
                    _state.update { it.copy(statusBanner = null, errorToast = e.message) }
                }
        }
    }

    fun removeAttachment(att: MediaAttachment) {
        att.file.delete()
        _state.update { it.copy(pendingAttachments = it.pendingAttachments - att) }
    }

    fun stopStreaming() {
        streamJob?.cancel()
        _state.update { it.copy(isStreaming = false, statusBanner = null) }
        refreshConversations()
    }

    fun clearErrorToast() {
        _state.update { it.copy(errorToast = null) }
    }

    fun sendMessage(
        text: String,
        extraAttachments: List<MediaAttachment> = emptyList(),
        voiceCallMode: Boolean = false,
        onVoiceSentence: ((String) -> Unit)? = null,
        onVoiceTurnDone: ((String) -> Unit)? = null
    ) {
        val attachments = _state.value.pendingAttachments + extraAttachments
        if (text.isBlank() && attachments.isEmpty()) return

        val mediaLabel = attachments.joinToString(" · ") {
            when {
                it.mimeType.startsWith("image/") -> "📷 图片"
                it.mimeType.startsWith("audio/") -> "🎤 语音"
                it.mimeType.startsWith("video/") -> "🎬 短视频"
                else -> "📎 文件"
            }
        }
        val userBubble = ChatMessageItem(
            id = "local_u_${System.currentTimeMillis()}",
            role = "user",
            content = text.ifBlank { if (mediaLabel.isNotBlank()) "（发送了多媒体消息）" else "" },
            mediaSummary = mediaLabel
        )
        val assistantBubbleId = "local_a_${System.currentTimeMillis()}"
        val assistantBubble = ChatMessageItem(
            id = assistantBubbleId,
            role = "assistant",
            content = ""
        )

        _state.update {
            it.copy(
                messages = it.messages + userBubble + assistantBubble,
                pendingAttachments = emptyList(),
                isStreaming = true,
                statusBanner = "正在连接助手…"
            )
        }

        val region = effectiveRegion()
        val convId = _state.value.currentConvId
        val webOnly = _state.value.webSearchOnly

        streamJob?.cancel()
        streamJob = viewModelScope.launch {
            val fullReply = StringBuilder()
            val sentenceBuf = StringBuilder()

            suspend fun handleEvent(ev: StreamEvent) {
                when (ev) {
                    is StreamEvent.ConversationCreated -> {
                        // Immediately insert new conversation into sidebar list so history is ALWAYS recorded & visible!
                        val newItem = ConversationItem(
                            id = ev.id,
                            title = ev.title,
                            pinned = false,
                            updatedAt = Instant.now().toString()
                        )
                        _state.update { st ->
                            val merged = listOf(newItem) + st.conversations.filterNot { it.id == ev.id }
                            st.copy(
                                currentConvId = ev.id,
                                currentConvTitle = ev.title,
                                conversations = merged
                            )
                        }
                    }
                    is StreamEvent.Status -> {
                        _state.update { it.copy(statusBanner = ev.message) }
                    }
                    is StreamEvent.BudgetWarning -> {
                        _state.update { it.copy(budgetWarning = ev.message) }
                    }
                    is StreamEvent.TextDelta -> {
                        fullReply.append(ev.text)
                        _state.update { st ->
                            st.copy(
                                statusBanner = null,
                                messages = st.messages.map { m ->
                                    if (m.id == assistantBubbleId) m.copy(content = fullReply.toString()) else m
                                }
                            )
                        }
                        if (voiceCallMode && onVoiceSentence != null) {
                            sentenceBuf.append(ev.text)
                            val s = sentenceBuf.toString()
                            val cutIdx = s.lastIndexOfAny(charArrayOf('。', '！', '？', '!', '?', '\n'))
                            if (cutIdx >= 6) {
                                val ready = s.substring(0, cutIdx + 1)
                                sentenceBuf.delete(0, cutIdx + 1)
                                onVoiceSentence(ready)
                            }
                        }
                    }
                    is StreamEvent.ClientToolRequest -> {
                        _state.update { it.copy(statusBanner = "正在手机本地执行实时查询...") }
                        val results = toolExecutor.executeAll(ev.calls)
                        _state.update { it.copy(statusBanner = "已拿到本地数据，AI 正在整理...") }
                        api.submitClientToolResults(ev.turnToken, results) { subEv ->
                            handleEvent(subEv)
                        }
                    }
                    is StreamEvent.Done -> {
                        _state.update {
                            it.copy(
                                currentConvId = ev.conversationId.ifBlank { it.currentConvId },
                                isStreaming = false,
                                statusBanner = null
                            )
                        }
                        if (voiceCallMode) {
                            val tail = sentenceBuf.toString().trim()
                            sentenceBuf.clear()
                            if (tail.isNotEmpty() && onVoiceSentence != null) {
                                onVoiceSentence(tail)
                            }
                            onVoiceTurnDone?.invoke(fullReply.toString())
                        } else if (_state.value.prefs.autoReadReply && fullReply.isNotBlank()) {
                            speakText(fullReply.toString(), flush = true)
                        }
                        refreshAll()
                    }
                    is StreamEvent.Error -> {
                        _state.update { st ->
                            st.copy(
                                isStreaming = false,
                                statusBanner = null,
                                errorToast = ev.message,
                                messages = st.messages.map { m ->
                                    if (m.id == assistantBubbleId && m.content.isBlank()) {
                                        m.copy(content = "⚠️ ${ev.message}")
                                    } else m
                                }
                            )
                        }
                        refreshConversations()
                        if (voiceCallMode) {
                            onVoiceTurnDone?.invoke("")
                        }
                    }
                }
            }

            try {
                api.streamChat(
                    conversationId = convId,
                    text = text,
                    region = region,
                    voiceCallMode = voiceCallMode,
                    webSearchOnly = webOnly,
                    attachments = attachments,
                    onEvent = { ev -> handleEvent(ev) }
                )
            } catch (e: Exception) {
                _state.update { it.copy(isStreaming = false, statusBanner = null, errorToast = e.message) }
                refreshConversations()
                if (voiceCallMode) onVoiceTurnDone?.invoke("")
            } finally {
                attachments.forEach { runCatching { it.file.delete() } }
            }
        }
    }

    // --- Family Space ---

    fun loadFamilyData() {
        viewModelScope.launch {
            runCatching {
                val mems = api.listMemories()
                val trips = api.listTrips()
                _state.update { it.copy(memories = mems, trips = trips) }
            }.onFailure { e -> _state.update { it.copy(errorToast = e.message) } }
        }
    }

    fun addMemory(category: String, region: String, title: String, content: String) {
        viewModelScope.launch {
            runCatching { api.upsertMemory(category, region, title, content) }
                .onSuccess { loadFamilyData() }
                .onFailure { e -> _state.update { it.copy(errorToast = e.message) } }
        }
    }

    fun deleteMemory(id: String) {
        viewModelScope.launch {
            runCatching { api.deleteMemory(id) }
                .onSuccess { loadFamilyData() }
                .onFailure { e -> _state.update { it.copy(errorToast = e.message) } }
        }
    }

    fun addTrip(title: String, date: String, origin: String, dest: String, code: String, details: String) {
        viewModelScope.launch {
            runCatching { api.upsertTrip(title, date, origin, dest, code, details) }
                .onSuccess { loadFamilyData() }
                .onFailure { e -> _state.update { it.copy(errorToast = e.message) } }
        }
    }

    fun deleteTrip(id: String) {
        viewModelScope.launch {
            runCatching { api.deleteTrip(id) }
                .onSuccess { loadFamilyData() }
                .onFailure { e -> _state.update { it.copy(errorToast = e.message) } }
        }
    }

    override fun onCleared() {
        tts?.shutdown()
        super.onCleared()
    }
}
