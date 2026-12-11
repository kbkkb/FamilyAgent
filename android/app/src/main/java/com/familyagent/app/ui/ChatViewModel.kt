package com.familyagent.app.ui

import android.app.Application
import android.media.MediaPlayer
import android.net.Uri
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.familyagent.app.BuildConfig
import com.familyagent.app.data.ApiClient
import com.familyagent.app.data.AppUpdateInfo
import com.familyagent.app.data.AuthInvalidException
import com.familyagent.app.data.AuthSession
import com.familyagent.app.data.ChatMessageItem
import com.familyagent.app.data.ConversationItem
import com.familyagent.app.data.FamilyDeviceItem
import com.familyagent.app.data.FamilyMemberItem
import com.familyagent.app.data.InviteCodeItem
import com.familyagent.app.data.LocalHistoryCache
import com.familyagent.app.data.MediaAttachment
import com.familyagent.app.data.MediaHelper
import com.familyagent.app.data.SessionStore
import com.familyagent.app.data.SharedMemoryItem
import com.familyagent.app.data.SharedTripItem
import com.familyagent.app.data.StreamEvent
import com.familyagent.app.data.UsageReportResponse
import com.familyagent.app.data.UserPreferences
import com.familyagent.app.tools.ClientToolExecutor
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import java.io.File
import java.time.Instant
import java.util.Locale
import kotlin.coroutines.resume

data class UiState(
    val session: AuthSession = AuthSession("", "", "", "", "", "", "member"),
    val prefs: UserPreferences = UserPreferences(),
    val isPairingBusy: Boolean = false,
    val pairingError: String? = null,
    val activeProvider: String = "",
    val activeModel: String = "",
    val serverVersion: String = "",
    val cloudTtsEnabled: Boolean = false,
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
    val invites: List<InviteCodeItem> = emptyList(),
    val familyMembers: List<FamilyMemberItem> = emptyList(),
    val familyDevices: List<FamilyDeviceItem> = emptyList(),
    val latestInvite: InviteCodeItem? = null,
    val isMemberAdminBusy: Boolean = false,
    val isSpeaking: Boolean = false,
    val sharedDraftText: String = "",
    val historySearchQuery: String = ""
)

private data class CloudSpeechTask(
    val text: String,
    val isFinal: Boolean,
    val onFinished: (() -> Unit)?
)

class ChatViewModel(app: Application) : AndroidViewModel(app) {
    val store = SessionStore(app)
    val api = ApiClient(store)
    val mediaHelper = MediaHelper(app)
    val toolExecutor = ClientToolExecutor(app)
    val localCache = LocalHistoryCache(app)

    private val _state = MutableStateFlow(
        UiState(
            session = store.load(),
            prefs = store.loadPrefs(),
            regionMode = store.getRegionMode(),
            conversations = localCache.loadConversations()
        )
    )
    val state: StateFlow<UiState> = _state.asStateFlow()

    private var streamJob: Job? = null
    private var didInitialUpdateCheck = false
    private var tts: TextToSpeech? = null
    @Volatile
    private var ttsReady = false
    private var onTtsIdleCallback: (() -> Unit)? = null
    private val cloudSpeechQueue = ArrayDeque<CloudSpeechTask>()
    private var cloudSpeechJob: Job? = null
    private var mediaPlayer: MediaPlayer? = null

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
        localCache.clearAll()
        return bytes / 1024L
    }

    fun speakText(text: String, flush: Boolean = true, isFinal: Boolean = false, onFinished: (() -> Unit)? = null) {
        val clean = text
            .replace(Regex("[#*`>_~]"), "")
            .replace(Regex("\\[(.*?)]\\(.*?\\)"), "$1")
            .trim()

        if (_state.value.cloudTtsEnabled) {
            if (flush) {
                stopCloudSpeechOnly()
                tts?.stop()
            }
            synchronized(cloudSpeechQueue) {
                cloudSpeechQueue.addLast(CloudSpeechTask(clean, isFinal, onFinished))
            }
            if (cloudSpeechJob?.isActive != true) {
                cloudSpeechJob = viewModelScope.launch { processCloudSpeechQueue() }
            }
            return
        }

        speakLocalTts(clean, flush, isFinal, onFinished)
    }

    private fun speakLocalTts(clean: String, flush: Boolean, isFinal: Boolean, onFinished: (() -> Unit)?) {
        if (!ttsReady || clean.isBlank()) {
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

    private suspend fun processCloudSpeechQueue() {
        val cacheDir = getApplication<Application>().cacheDir
        while (true) {
            val task = synchronized(cloudSpeechQueue) {
                if (cloudSpeechQueue.isEmpty()) null else cloudSpeechQueue.removeFirst()
            } ?: break

            val hasSpeakable = task.text.any { it.isLetterOrDigit() }
            if (hasSpeakable) {
                val mp3 = api.fetchCloudTtsAudio(cacheDir, task.text, _state.value.prefs.ttsSpeechRate)
                if (mp3 != null) {
                    playMp3Suspending(mp3)
                    runCatching { mp3.delete() }
                } else {
                    // Graceful fallback to free system TTS if Cloud TTS fails or isn't reachable
                    speakLocalTts(task.text, flush = false, isFinal = task.isFinal, onFinished = task.onFinished)
                    if (task.isFinal) return
                    continue
                }
            }
            if (task.isFinal) {
                _state.update { it.copy(isSpeaking = false) }
                task.onFinished?.invoke()
            }
        }
        _state.update { it.copy(isSpeaking = false) }
    }

    private suspend fun playMp3Suspending(file: File) = withContext(Dispatchers.Main) {
        suspendCancellableCoroutine<Unit> { cont ->
            val mp = MediaPlayer()
            mediaPlayer = mp
            try {
                mp.setDataSource(file.absolutePath)
                mp.setOnPreparedListener { player ->
                    _state.update { it.copy(isSpeaking = true) }
                    player.start()
                }
                mp.setOnCompletionListener { player ->
                    runCatching { player.release() }
                    if (mediaPlayer === player) mediaPlayer = null
                    if (cont.isActive) cont.resume(Unit)
                }
                mp.setOnErrorListener { player, _, _ ->
                    runCatching { player.release() }
                    if (mediaPlayer === player) mediaPlayer = null
                    if (cont.isActive) cont.resume(Unit)
                    true
                }
                cont.invokeOnCancellation {
                    runCatching { mp.stop() }
                    runCatching { mp.release() }
                    if (mediaPlayer === mp) mediaPlayer = null
                }
                mp.prepareAsync()
            } catch (_: Exception) {
                runCatching { mp.release() }
                if (mediaPlayer === mp) mediaPlayer = null
                if (cont.isActive) cont.resume(Unit)
            }
        }
    }

    private fun stopCloudSpeechOnly() {
        synchronized(cloudSpeechQueue) { cloudSpeechQueue.clear() }
        cloudSpeechJob?.cancel()
        cloudSpeechJob = null
        runCatching { mediaPlayer?.stop() }
        runCatching { mediaPlayer?.release() }
        mediaPlayer = null
    }

    fun stopSpeaking() {
        onTtsIdleCallback = null
        stopCloudSpeechOnly()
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

    private fun handleAuthInvalid(reason: String) {
        stopSpeaking()
        streamJob?.cancel()
        localCache.clearAll()
        store.clearSession()
        didInitialUpdateCheck = false
        _state.value = UiState(
            session = store.load(),
            prefs = store.loadPrefs(),
            regionMode = store.getRegionMode(),
            pairingError = reason
        )
    }

    fun logout() {
        stopSpeaking()
        streamJob?.cancel()
        localCache.clearAll()
        didInitialUpdateCheck = false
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
            var authFailed = false
            runCatching { api.getMe() }
                .onSuccess { me ->
                    val b = me.optJSONObject("budget")
                    val serverName = me.optString("display_name", "")
                    val serverRole = me.optString("role", "").ifBlank { _state.value.session.role }
                    val serverCanInvite = me.optBoolean("can_invite", serverRole == "admin")
                    val serverCanEditFamily = me.optBoolean("can_edit_family", true)
                    if (serverName.isNotBlank()) store.updateDisplayName(serverName)
                    store.updatePermissions(serverRole, serverCanInvite, serverCanEditFamily)
                    _state.update { st ->
                        st.copy(
                            session = st.session.copy(
                                displayName = if (serverName.isNotBlank()) serverName else st.session.displayName,
                                role = serverRole,
                                canInvite = serverCanInvite,
                                canEditFamily = serverCanEditFamily
                            ),
                            activeProvider = me.optString("active_provider", st.activeProvider),
                            activeModel = me.optString("active_model", st.activeModel),
                            serverVersion = me.optString("server_version", st.serverVersion),
                            cloudTtsEnabled = me.optBoolean("cloud_tts_enabled", st.cloudTtsEnabled),
                            maxVideoSeconds = me.optInt("max_video_seconds", 20),
                            monthlyUsedUSD = b?.optDouble("monthly_used_usd", 0.0) ?: st.monthlyUsedUSD,
                            monthlyHardUSD = b?.optDouble("monthly_hard_usd", 0.0) ?: st.monthlyHardUSD
                        )
                    }
                }
                .onFailure { e ->
                    if (e is AuthInvalidException) {
                        authFailed = true
                        handleAuthInvalid(e.message ?: "设备已被移除或登录已失效，请重新绑定")
                    }
                }
            if (authFailed) return@launch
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
                    localCache.saveConversations(convs)
                    _state.update { st ->
                        val activeTitle = convs.firstOrNull { it.id == st.currentConvId }?.title
                            ?: if (st.currentConvId == null) "新对话" else st.currentConvTitle
                        st.copy(conversations = convs, currentConvTitle = activeTitle)
                    }
                }
        }
    }

    fun setHistorySearchQuery(query: String) {
        _state.update { it.copy(historySearchQuery = query) }
    }

    fun selectConversation(convId: String) {
        streamJob?.cancel()
        val foundTitle = _state.value.conversations.firstOrNull { it.id == convId }?.title ?: "历史对话"
        val cachedMsgs = localCache.loadMessages(convId)
        viewModelScope.launch {
            _state.update {
                it.copy(
                    currentConvId = convId,
                    currentConvTitle = foundTitle,
                    messages = cachedMsgs,
                    isStreaming = false,
                    statusBanner = if (cachedMsgs.isEmpty()) "加载历史记录中..." else null
                )
            }
            runCatching { api.listMessages(convId) }
                .onSuccess { serverMsgs ->
                    val merged = mergeLocalMeta(serverMsgs, cachedMsgs)
                    localCache.saveMessages(convId, merged)
                    _state.update { it.copy(messages = merged, statusBanner = null) }
                    prefetchGeneratedImages(convId, merged)
                }
                .onFailure { e ->
                    _state.update {
                        it.copy(
                            statusBanner = null,
                            errorToast = if (cachedMsgs.isNotEmpty()) "当前离线，已显示本地缓存记录" else e.message
                        )
                    }
                }
        }
    }

    private fun prefetchGeneratedImages(convId: String, msgs: List<ChatMessageItem>) {
        val pending = msgs.filter {
            it.remoteImagePath.isNotBlank() &&
                (it.localImagePath.isBlank() || !File(it.localImagePath).exists())
        }
        if (pending.isEmpty()) return
        val cacheDir = getApplication<Application>().cacheDir
        pending.forEach { target ->
            viewModelScope.launch {
                val localPath = runCatching { api.downloadGeneratedImage(target.remoteImagePath, cacheDir) }.getOrNull()
                if (!localPath.isNullOrBlank()) {
                    var snapshot: List<ChatMessageItem>? = null
                    _state.update { st ->
                        if (st.currentConvId != convId) st
                        else {
                            val next = st.messages.map { m ->
                                if (m.id == target.id || m.remoteImagePath == target.remoteImagePath) {
                                    m.copy(localImagePath = localPath)
                                } else m
                            }
                            snapshot = next
                            st.copy(messages = next)
                        }
                    }
                    snapshot?.let { localCache.saveMessages(convId, it) }
                }
            }
        }
    }

    fun retryLoadGeneratedImage(msgId: String, remotePath: String) {
        if (remotePath.isBlank()) return
        val convId = _state.value.currentConvId
        val cacheDir = getApplication<Application>().cacheDir
        viewModelScope.launch {
            val localPath = runCatching { api.downloadGeneratedImage(remotePath, cacheDir) }.getOrNull()
            if (!localPath.isNullOrBlank()) {
                var snapshot: List<ChatMessageItem>? = null
                _state.update { st ->
                    val next = st.messages.map { m ->
                        if (m.id == msgId || m.remoteImagePath == remotePath) {
                            m.copy(localImagePath = localPath)
                        } else m
                    }
                    snapshot = next
                    st.copy(messages = next)
                }
                if (!convId.isNullOrBlank()) {
                    snapshot?.let { localCache.saveMessages(convId, it) }
                }
            } else {
                _state.update { it.copy(errorToast = "图片加载失败，请检查网络后重试") }
            }
        }
    }

    private fun mergeLocalMeta(serverMsgs: List<ChatMessageItem>, localMsgs: List<ChatMessageItem>): List<ChatMessageItem> {
        if (localMsgs.isEmpty()) return serverMsgs
        val byId = localMsgs.associateBy { it.id }
        val localThumbs = localMsgs.filter { it.role == "user" && it.localImagePath.isNotBlank() }
        val localMems = localMsgs.filter { it.role == "assistant" && it.savedMemoryId.isNotBlank() }
        return serverMsgs.map { sm ->
            val direct = byId[sm.id]
            val thumb = direct?.localImagePath?.takeIf { it.isNotBlank() }
                ?: if (sm.role == "user" && sm.mediaSummary.contains("图片")) {
                    localThumbs.firstOrNull { it.content == sm.content }?.localImagePath.orEmpty()
                } else ""
            val mem = direct?.takeIf { it.savedMemoryId.isNotBlank() }
                ?: if (sm.role == "assistant") {
                    localMems.firstOrNull { it.content == sm.content }
                } else null
            sm.copy(
                localImagePath = thumb,
                savedMemoryId = mem?.savedMemoryId.orEmpty(),
                savedMemoryTitle = mem?.savedMemoryTitle.orEmpty()
            )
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

    fun addDocumentUri(uri: Uri) {
        viewModelScope.launch {
            _state.update { it.copy(statusBanner = "正在准备文档附件...") }
            runCatching { mediaHelper.prepareDocument(uri) }
                .onSuccess { att ->
                    _state.update { it.copy(pendingAttachments = it.pendingAttachments + att, statusBanner = null) }
                }
                .onFailure { e ->
                    _state.update { it.copy(statusBanner = null, errorToast = e.message) }
                }
        }
    }

    fun handleIncomingShare(text: String?, streamUri: Uri?, mimeType: String?) {
        if (!text.isNullOrBlank()) {
            val draft = if (text.contains("http://") || text.contains("https://")) {
                "请帮我读一下并总结这个链接内容：\n$text"
            } else {
                text
            }
            _state.update { it.copy(sharedDraftText = draft, errorToast = "已接收系统分享，可直接发送") }
        }
        if (streamUri != null) {
            val mt = mimeType.orEmpty().lowercase()
            when {
                mt.startsWith("image/") -> addImageUri(streamUri)
                mt.startsWith("video/") -> addVideoUri(streamUri)
                else -> addDocumentUri(streamUri)
            }
        }
    }

    fun consumeSharedDraftText() {
        _state.update { it.copy(sharedDraftText = "") }
    }

    fun undoSavedMemory(messageId: String, memoryId: String) {
        if (memoryId.isBlank()) return
        viewModelScope.launch {
            runCatching { api.deleteMemory(memoryId) }
                .onSuccess {
                    _state.update { st ->
                        val updatedMsgs = st.messages.map { m ->
                            if (m.id == messageId) m.copy(savedMemoryId = "", savedMemoryTitle = "") else m
                        }
                        st.currentConvId?.let { cid -> localCache.saveMessages(cid, updatedMsgs) }
                        st.copy(messages = updatedMsgs, errorToast = "已撤销该条自动记忆")
                    }
                    loadFamilyData()
                }
                .onFailure { e ->
                    _state.update { it.copy(errorToast = "撤销记忆失败：${e.message}") }
                }
        }
    }

    fun regenerateAssistantMessage(assistantMessageId: String) {
        if (_state.value.isStreaming) return
        val msgs = _state.value.messages
        val idx = msgs.indexOfFirst { it.id == assistantMessageId }
        if (idx <= 0) return
        val prevUser = msgs.subList(0, idx).lastOrNull { it.role == "user" } ?: return
        val prompt = prevUser.content.trim()
        if (prompt.isBlank() || prompt == "（发送了多媒体消息）") {
            _state.update { it.copy(errorToast = "纯多媒体消息请重新上传附件后发送") }
            return
        }
        sendMessage(prompt)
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
                it.mimeType == "application/pdf" || it.mimeType.startsWith("text/") -> "📄 ${it.displayName}"
                else -> "📎 ${it.displayName}"
            }
        }
        val firstImageThumb = attachments.firstOrNull { it.mimeType.startsWith("image/") }
            ?.let { mediaHelper.savePersistentThumb(it.file) }
            .orEmpty()
        val userBubble = ChatMessageItem(
            id = "local_u_${System.currentTimeMillis()}",
            role = "user",
            content = text.ifBlank { if (mediaLabel.isNotBlank()) "（发送了多媒体消息）" else "" },
            mediaSummary = mediaLabel,
            localImagePath = firstImageThumb
        )
        val assistantBubbleId = "local_a_${System.currentTimeMillis()}"
        val assistantBubble = ChatMessageItem(
            id = assistantBubbleId,
            role = "assistant",
            content = ""
        )

        val wasNewConv = _state.value.currentConvId == null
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
                    is StreamEvent.MemorySaved -> {
                        _state.update { st ->
                            st.copy(
                                messages = st.messages.map { m ->
                                    if (m.id == assistantBubbleId) {
                                        m.copy(savedMemoryId = ev.id, savedMemoryTitle = ev.title)
                                    } else m
                                }
                            )
                        }
                    }
                    is StreamEvent.ImageGenerated -> {
                        val url = ev.url
                        _state.update { st ->
                            st.copy(
                                statusBanner = "图片已绘制，正在加载…",
                                messages = st.messages.map { m ->
                                    if (m.id == assistantBubbleId) m.copy(remoteImagePath = url) else m
                                }
                            )
                        }
                        if (url.isNotBlank()) {
                            viewModelScope.launch {
                                val localPath = runCatching {
                                    api.downloadGeneratedImage(url, getApplication<Application>().cacheDir)
                                }.getOrNull()
                                if (!localPath.isNullOrBlank()) {
                                    var activeConvId = ""
                                    var updatedMsgs: List<ChatMessageItem> = emptyList()
                                    _state.update { st ->
                                        activeConvId = st.currentConvId.orEmpty()
                                        updatedMsgs = st.messages.map { m ->
                                            if (m.id == assistantBubbleId || m.remoteImagePath == url) {
                                                m.copy(localImagePath = localPath, remoteImagePath = url)
                                            } else m
                                        }
                                        st.copy(messages = updatedMsgs)
                                    }
                                    if (activeConvId.isNotBlank() && updatedMsgs.isNotEmpty()) {
                                        localCache.saveMessages(activeConvId, updatedMsgs)
                                    }
                                }
                            }
                        }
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
                        val finalConvId = ev.conversationId.ifBlank { _state.value.currentConvId.orEmpty() }
                        _state.update { st ->
                            val updatedMsgs = st.messages.map { m ->
                                if (m.id == assistantBubbleId && ev.model.isNotBlank()) m.copy(model = ev.model) else m
                            }
                            if (finalConvId.isNotBlank()) {
                                localCache.saveMessages(finalConvId, updatedMsgs)
                            }
                            st.copy(
                                currentConvId = finalConvId.ifBlank { st.currentConvId },
                                messages = updatedMsgs,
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
                        if (wasNewConv) {
                            // Backend refines first-turn conversation title asynchronously; refresh once ready
                            viewModelScope.launch {
                                delay(2800)
                                refreshConversations()
                            }
                        }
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
            } catch (e: AuthInvalidException) {
                if (voiceCallMode) onVoiceTurnDone?.invoke("")
                handleAuthInvalid(e.message ?: "设备已被移除或登录已失效，请重新绑定")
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
            }.onFailure { e ->
                if (e is AuthInvalidException) {
                    handleAuthInvalid(e.message ?: "设备已被移除或登录已失效，请重新绑定")
                } else {
                    _state.update { it.copy(errorToast = e.message) }
                }
            }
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

    // --- Usage Analytics ---

    suspend fun fetchUsageReport(
        fromDate: String = "",
        toDate: String = "",
        userId: String = "",
        model: String = "",
        kind: String = "",
        tzOffsetMin: Int = 0,
        limit: Int = 40,
        offset: Int = 0
    ): Result<UsageReportResponse> {
        return runCatching {
            api.fetchUsageReport(
                fromDate = fromDate,
                toDate = toDate,
                userId = userId,
                model = model,
                kind = kind,
                tzOffsetMin = tzOffsetMin,
                limit = limit,
                offset = offset
            )
        }.onFailure { e ->
            if (e is AuthInvalidException) {
                handleAuthInvalid(e.message ?: "设备已被移除或登录已失效，请重新绑定")
            }
        }
    }

    // --- Mobile Member Permissions & Invites ---

    fun loadMemberAdminData() {
        val sess = _state.value.session
        if (!sess.effectiveCanInvite) return
        viewModelScope.launch {
            _state.update { it.copy(isMemberAdminBusy = true) }
            runCatching {
                val invs = api.listFamilyInvites()
                val mems = if (sess.isAdmin) api.listFamilyMembers() else emptyList()
                val devs = if (sess.isAdmin) api.listFamilyDevices() else emptyList()
                Triple(invs, mems, devs)
            }.onSuccess { (invs, mems, devs) ->
                _state.update {
                    it.copy(
                        isMemberAdminBusy = false,
                        invites = invs,
                        familyMembers = mems,
                        familyDevices = devs
                    )
                }
            }.onFailure { e ->
                _state.update { it.copy(isMemberAdminBusy = false, errorToast = e.message) }
            }
        }
    }

    fun createFamilyInvite(
        displayNameHint: String,
        role: String,
        ttlMinutes: Int,
        targetUserId: String = ""
    ) {
        viewModelScope.launch {
            _state.update { it.copy(isMemberAdminBusy = true) }
            runCatching { api.createFamilyInvite(displayNameHint, role, ttlMinutes, targetUserId) }
                .onSuccess { inv ->
                    val label = if (inv.targetUserId.isNotBlank()) "换机重登码" else "邀请码"
                    _state.update {
                        it.copy(
                            isMemberAdminBusy = false,
                            latestInvite = inv,
                            errorToast = "已生成$label ${inv.code}"
                        )
                    }
                    loadMemberAdminData()
                }
                .onFailure { e ->
                    _state.update { it.copy(isMemberAdminBusy = false, errorToast = e.message) }
                }
        }
    }

    fun revokeFamilyInvite(code: String) {
        viewModelScope.launch {
            runCatching { api.revokeFamilyInvite(code) }
                .onSuccess {
                    _state.update { st ->
                        st.copy(
                            latestInvite = if (st.latestInvite?.code == code) null else st.latestInvite,
                            errorToast = "邀请码已撤销作废"
                        )
                    }
                    loadMemberAdminData()
                }
                .onFailure { e -> _state.update { it.copy(errorToast = e.message) } }
        }
    }

    fun updateMemberPermissions(
        userId: String,
        role: String? = null,
        canInvite: Boolean? = null,
        canEditFamily: Boolean? = null,
        disabled: Boolean? = null
    ) {
        viewModelScope.launch {
            runCatching { api.updateFamilyMemberPermissions(userId, role, canInvite, canEditFamily, disabled) }
                .onSuccess {
                    _state.update { it.copy(errorToast = "成员权限已更新并立即生效") }
                    loadMemberAdminData()
                }
                .onFailure { e -> _state.update { it.copy(errorToast = e.message) } }
        }
    }

    fun revokeFamilyDevice(deviceId: String) {
        viewModelScope.launch {
            runCatching { api.revokeFamilyDevice(deviceId) }
                .onSuccess {
                    _state.update { it.copy(errorToast = "设备已秒级踢出") }
                    loadMemberAdminData()
                }
                .onFailure { e -> _state.update { it.copy(errorToast = e.message) } }
        }
    }

    fun deleteFamilyMember(userId: String) {
        viewModelScope.launch {
            runCatching { api.deleteFamilyMember(userId) }
                .onSuccess {
                    _state.update { it.copy(errorToast = "已彻底删除该成员") }
                    loadMemberAdminData()
                }
                .onFailure { e -> _state.update { it.copy(errorToast = e.message) } }
        }
    }

    fun deleteFamilyDevice(deviceId: String) {
        viewModelScope.launch {
            runCatching { api.deleteFamilyDevice(deviceId) }
                .onSuccess {
                    _state.update { it.copy(errorToast = "设备记录已删除") }
                    loadMemberAdminData()
                }
                .onFailure { e -> _state.update { it.copy(errorToast = e.message) } }
        }
    }

    override fun onCleared() {
        stopCloudSpeechOnly()
        tts?.shutdown()
        super.onCleared()
    }
}
