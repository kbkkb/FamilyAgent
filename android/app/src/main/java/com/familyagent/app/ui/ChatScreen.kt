package com.familyagent.app.ui

import android.Manifest
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Call
import androidx.compose.material.icons.filled.CameraAlt
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.EditNote
import androidx.compose.material.icons.filled.Groups
import androidx.compose.material.icons.filled.Image
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.Public
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Stop
import androidx.compose.material.icons.filled.Videocam
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DrawerValue
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.InputChip
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalDrawerSheet
import androidx.compose.material3.ModalNavigationDrawer
import androidx.compose.material3.NavigationDrawerItem
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.rememberDrawerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import com.familyagent.app.data.ChatMessageItem
import com.familyagent.app.data.ConversationItem
import com.familyagent.app.data.VoiceNoteRecorder
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ChatScreen(
    vm: ChatViewModel,
    onOpenFamily: () -> Unit,
    onOpenSettings: () -> Unit,
    onOpenVoiceCall: () -> Unit
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val state by vm.state.collectAsState()

    val drawerState = rememberDrawerState(DrawerValue.Closed)
    val listState = rememberLazyListState()
    val snackbarHost = remember { SnackbarHostState() }

    var inputText by remember { mutableStateOf("") }
    var showMediaTray by remember { mutableStateOf(false) }
    var isRecordingVoice by remember { mutableStateOf(false) }
    val voiceRecorder = remember { VoiceNoteRecorder(context) }
    var pendingCameraUri by remember { mutableStateOf<Uri?>(null) }
    var pendingDeleteConv by remember { mutableStateOf<ConversationItem?>(null) }
    var showUpdateDialog by remember { mutableStateOf(false) }

    val imagePicker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) vm.addImageUri(uri)
    }
    val videoPicker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) vm.addVideoUri(uri)
    }
    val cameraLauncher = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { ok ->
        if (ok && pendingCameraUri != null) {
            vm.addImageUri(pendingCameraUri!!)
        }
        pendingCameraUri = null
    }
    val audioPermLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) {
            runCatching { voiceRecorder.start() }
                .onSuccess { isRecordingVoice = true }
        } else {
            Toast.makeText(context, "需要麦克风权限才能发语音", Toast.LENGTH_SHORT).show()
        }
    }
    val locPermLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { _ -> }

    LaunchedEffect(Unit) {
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_COARSE_LOCATION) != PackageManager.PERMISSION_GRANTED) {
            locPermLauncher.launch(Manifest.permission.ACCESS_COARSE_LOCATION)
        }
    }

    // Refresh conversation history automatically every time the sidebar drawer is opened
    LaunchedEffect(drawerState.currentValue) {
        if (drawerState.currentValue == DrawerValue.Open) {
            vm.refreshConversations()
        }
    }

    LaunchedEffect(state.errorToast) {
        val err = state.errorToast
        if (!err.isNullOrBlank()) {
            snackbarHost.showSnackbar(err)
            vm.clearErrorToast()
        }
    }

    LaunchedEffect(state.messages.size, state.messages.lastOrNull()?.content?.length) {
        if (state.messages.isNotEmpty()) {
            listState.animateScrollToItem(state.messages.lastIndex)
        }
    }

    ModalNavigationDrawer(
        drawerState = drawerState,
        drawerContent = {
            ModalDrawerSheet(modifier = Modifier.widthIn(max = 310.dp)) {
                Column(modifier = Modifier.fillMaxSize().padding(14.dp)) {
                    Text("FamilyAgent", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
                    Text(
                        "${state.session.displayName} · ${state.activeModel.ifBlank { "未配置模型" }}",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )

                    Spacer(Modifier.height(12.dp))
                    // Prominent full-width New Chat button like ChatGPT / Gemini
                    Button(
                        onClick = {
                            vm.startNewConversation()
                            scope.launch { drawerState.close() }
                        },
                        modifier = Modifier.fillMaxWidth().height(44.dp),
                        shape = RoundedCornerShape(12.dp)
                    ) {
                        Icon(Icons.Default.EditNote, contentDescription = null)
                        Spacer(Modifier.width(8.dp))
                        Text("开启新对话", fontWeight = FontWeight.SemiBold)
                    }

                    Spacer(Modifier.height(10.dp))
                    Text(
                        "我的历史对话 (${state.conversations.size})",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    Spacer(Modifier.height(6.dp))

                    LazyColumn(modifier = Modifier.weight(1f)) {
                        if (state.conversations.isEmpty()) {
                            item {
                                Text(
                                    "暂无历史对话，发送消息后会自动记录在这里。",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.padding(vertical = 12.dp)
                                )
                            }
                        }
                        items(state.conversations, key = { it.id }) { conv ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(10.dp))
                                    .background(
                                        if (conv.id == state.currentConvId) MaterialTheme.colorScheme.primaryContainer
                                        else MaterialTheme.colorScheme.surface
                                    )
                                    .clickable {
                                        vm.selectConversation(conv.id)
                                        scope.launch { drawerState.close() }
                                    }
                                    .padding(horizontal = 10.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = conv.title,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    fontWeight = if (conv.id == state.currentConvId) FontWeight.SemiBold else FontWeight.Normal,
                                    modifier = Modifier.weight(1f)
                                )
                                IconButton(
                                    onClick = { pendingDeleteConv = conv },
                                    modifier = Modifier.size(28.dp)
                                ) {
                                    Icon(Icons.Default.Delete, contentDescription = "删除对话", modifier = Modifier.size(16.dp))
                                }
                            }
                            Spacer(Modifier.height(4.dp))
                        }
                    }

                    HorizontalDivider(modifier = Modifier.padding(vertical = 8.dp))
                    NavigationDrawerItem(
                        label = { Text("家庭共享记忆与行程") },
                        icon = { Icon(Icons.Default.Groups, contentDescription = null) },
                        selected = false,
                        onClick = {
                            scope.launch { drawerState.close() }
                            onOpenFamily()
                        }
                    )
                    NavigationDrawerItem(
                        label = { Text("个人设置") },
                        icon = { Icon(Icons.Default.Settings, contentDescription = null) },
                        selected = false,
                        onClick = {
                            scope.launch { drawerState.close() }
                            onOpenSettings()
                        }
                    )
                }
            }
        }
    ) {
        Scaffold(
            snackbarHost = { SnackbarHost(snackbarHost) },
            topBar = {
                TopAppBar(
                    navigationIcon = {
                        IconButton(onClick = { scope.launch { drawerState.open() } }) {
                            Icon(Icons.Default.Menu, contentDescription = "历史对话与菜单")
                        }
                    },
                    title = {
                        Text(
                            text = state.currentConvTitle.ifBlank { "新对话" },
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.SemiBold
                        )
                    },
                    actions = {
                        // Direct one-tap New Chat action right in the top bar!
                        IconButton(onClick = { vm.startNewConversation() }) {
                            Icon(Icons.Default.EditNote, contentDescription = "新建对话")
                        }
                        IconButton(onClick = onOpenVoiceCall) {
                            Icon(Icons.Default.Call, contentDescription = "免提语音通话", tint = MaterialTheme.colorScheme.primary)
                        }
                        IconButton(onClick = onOpenSettings) {
                            Icon(Icons.Default.Settings, contentDescription = "个人设置")
                        }
                    }
                )
            }
        ) { padding ->
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(padding)
                    .imePadding()
            ) {
                if (!state.budgetWarning.isNullOrBlank()) {
                    Surface(color = MaterialTheme.colorScheme.secondaryContainer, modifier = Modifier.fillMaxWidth()) {
                        Text(
                            text = "💡 ${state.budgetWarning}",
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.padding(horizontal = 14.dp, vertical = 6.dp)
                        )
                    }
                }

                val availUpdate = state.updateInfo
                if (availUpdate != null && availUpdate.hasUpdate && !state.updateBannerDismissed) {
                    Surface(
                        color = MaterialTheme.colorScheme.primaryContainer,
                        modifier = Modifier.fillMaxWidth().clickable { showUpdateDialog = true }
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "🎉 发现新版本 ${availUpdate.latestVersion}，点击查看并一键更新",
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.onPrimaryContainer,
                                modifier = Modifier.weight(1f)
                            )
                            IconButton(
                                onClick = { vm.dismissUpdateBanner() },
                                modifier = Modifier.size(24.dp)
                            ) {
                                Icon(Icons.Default.Close, contentDescription = "稍后提醒", modifier = Modifier.size(16.dp))
                            }
                        }
                    }
                }

                if (state.isStreaming || !state.statusBanner.isNullOrBlank()) {
                    LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
                    if (!state.isStreaming && !state.statusBanner.isNullOrBlank()) {
                        Text(
                            text = state.statusBanner!!,
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp)
                        )
                    }
                }

                if (state.messages.isEmpty()) {
                    EmptyWelcomePane(
                        displayName = state.session.displayName,
                        onQuickPrompt = { prompt -> vm.sendMessage(prompt) },
                        modifier = Modifier.weight(1f)
                    )
                } else {
                    LazyColumn(
                        state = listState,
                        modifier = Modifier.weight(1f).fillMaxWidth(),
                        contentPadding = PaddingValues(14.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        items(state.messages, key = { it.id }) { msg ->
                            val isStreamingBubble = state.isStreaming &&
                                msg.role == "assistant" &&
                                msg.id == state.messages.lastOrNull()?.id
                            MessageBubble(
                                msg = msg,
                                fontScale = state.prefs.fontScale,
                                isStreaming = isStreamingBubble,
                                liveStatus = if (isStreamingBubble) state.statusBanner else null,
                                isSpeaking = state.isSpeaking,
                                onCopy = { copyToClipboard(context, stripMarkdownForPlainShare(msg.content)) },
                                onShare = { shareText(context, stripMarkdownForPlainShare(msg.content)) },
                                onSpeak = {
                                    if (state.isSpeaking) vm.stopSpeaking() else vm.speakText(msg.content)
                                }
                            )
                        }
                    }
                }

                if (state.pendingAttachments.isNotEmpty()) {
                    LazyRow(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        items(state.pendingAttachments) { att ->
                            InputChip(
                                selected = true,
                                onClick = { vm.removeAttachment(att) },
                                label = { Text(att.displayName.take(18)) },
                                trailingIcon = { Icon(Icons.Default.Close, contentDescription = "移除", modifier = Modifier.size(16.dp)) }
                            )
                        }
                    }
                }

                if (showMediaTray) {
                    LazyRow(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 6.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        item {
                            AssistChip(
                                onClick = {
                                    val (_, uri) = vm.mediaHelper.createCameraImageFile()
                                    pendingCameraUri = uri
                                    cameraLauncher.launch(uri)
                                },
                                label = { Text("拍照问") },
                                leadingIcon = { Icon(Icons.Default.CameraAlt, contentDescription = null, modifier = Modifier.size(18.dp)) }
                            )
                        }
                        item {
                            AssistChip(
                                onClick = {
                                    imagePicker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly))
                                },
                                label = { Text("相册图片") },
                                leadingIcon = { Icon(Icons.Default.Image, contentDescription = null, modifier = Modifier.size(18.dp)) }
                            )
                        }
                        item {
                            AssistChip(
                                onClick = {
                                    videoPicker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.VideoOnly))
                                },
                                label = { Text("短视频(≤${state.maxVideoSeconds}s)") },
                                leadingIcon = { Icon(Icons.Default.Videocam, contentDescription = null, modifier = Modifier.size(18.dp)) }
                            )
                        }
                        item {
                            FilterChip(
                                selected = state.webSearchOnly,
                                onClick = { vm.toggleWebSearchOnly() },
                                label = { Text("联网搜索") },
                                leadingIcon = { Icon(Icons.Default.Public, contentDescription = null, modifier = Modifier.size(18.dp)) }
                            )
                        }
                    }
                }

                Surface(tonalElevation = 3.dp, modifier = Modifier.fillMaxWidth()) {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        IconButton(onClick = { showMediaTray = !showMediaTray }) {
                            Icon(if (showMediaTray) Icons.Default.Close else Icons.Default.Add, contentDescription = "更多输入")
                        }

                        if (isRecordingVoice) {
                            Surface(
                                color = MaterialTheme.colorScheme.errorContainer,
                                shape = RoundedCornerShape(20.dp),
                                modifier = Modifier.weight(1f).clickable {
                                    isRecordingVoice = false
                                    val att = voiceRecorder.stopAndGetAttachment()
                                    if (att != null) {
                                        vm.sendMessage(text = "", extraAttachments = listOf(att))
                                    }
                                }
                            ) {
                                Text(
                                    text = "🎙️ 正在录音中… 点击立刻发送",
                                    color = MaterialTheme.colorScheme.onErrorContainer,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp)
                                )
                            }
                        } else {
                            OutlinedTextField(
                                value = inputText,
                                onValueChange = { inputText = it },
                                placeholder = { Text("问任何问题，查天气、汇率、交通、火车票…") },
                                maxLines = 4,
                                shape = RoundedCornerShape(24.dp),
                                modifier = Modifier.weight(1f)
                            )
                        }

                        Spacer(Modifier.width(4.dp))

                        if (state.isStreaming) {
                            IconButton(onClick = { vm.stopStreaming() }) {
                                Icon(Icons.Default.Stop, contentDescription = "停止生成", tint = MaterialTheme.colorScheme.error)
                            }
                        } else if (inputText.isBlank() && state.pendingAttachments.isEmpty() && !isRecordingVoice) {
                            IconButton(onClick = {
                                if (ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED) {
                                    runCatching { voiceRecorder.start() }.onSuccess { isRecordingVoice = true }
                                } else {
                                    audioPermLauncher.launch(Manifest.permission.RECORD_AUDIO)
                                }
                            }) {
                                Icon(Icons.Default.Mic, contentDescription = "发送语音", tint = MaterialTheme.colorScheme.primary)
                            }
                        } else if (!isRecordingVoice) {
                            IconButton(onClick = {
                                val txt = inputText
                                inputText = ""
                                showMediaTray = false
                                vm.sendMessage(txt)
                            }) {
                                Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "发送", tint = MaterialTheme.colorScheme.primary)
                            }
                        }
                    }
                }
            }
        }
    }

    pendingDeleteConv?.let { target ->
        AlertDialog(
            onDismissRequest = { pendingDeleteConv = null },
            title = { Text("确认删除这条对话？") },
            text = {
                Text("将从手机历史列表中移除「${target.title}」。仅清理手机端显示，确认继续删除吗？")
            },
            confirmButton = {
                Button(
                    onClick = {
                        vm.deleteConversation(target.id)
                        pendingDeleteConv = null
                    },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error,
                        contentColor = MaterialTheme.colorScheme.onError
                    )
                ) {
                    Text("确认删除")
                }
            },
            dismissButton = {
                TextButton(onClick = { pendingDeleteConv = null }) {
                    Text("取消")
                }
            }
        )
    }

    val dialogUpd = state.updateInfo
    if (showUpdateDialog && dialogUpd != null && dialogUpd.hasUpdate) {
        AlertDialog(
            onDismissRequest = { if (!state.isDownloadingUpdate) showUpdateDialog = false },
            title = { Text("发现新版本 ${dialogUpd.latestVersion}") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        "当前 v${dialogUpd.currentVersion} → 最新 ${dialogUpd.latestVersion}" +
                            if (dialogUpd.apkSize > 0) "（约 ${"%.2f".format(dialogUpd.apkSize / 1048576.0)} MB）" else "",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.primary
                    )
                    if (dialogUpd.releaseNotes.isNotBlank()) {
                        Text(dialogUpd.releaseNotes.take(400), style = MaterialTheme.typography.bodySmall)
                    }
                    if (state.isDownloadingUpdate || state.updateDownloadLabel.isNotBlank()) {
                        Text(state.updateDownloadLabel, style = MaterialTheme.typography.labelSmall)
                        LinearProgressIndicator(
                            progress = { (state.updateDownloadPercent / 100f).coerceIn(0f, 1f) },
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        vm.downloadUpdateApk { apk ->
                            showUpdateDialog = false
                            installUpdateApk(context, apk)
                        }
                    },
                    enabled = !state.isDownloadingUpdate
                ) { Text(if (state.isDownloadingUpdate) "下载中…" else "立即下载并安装") }
            },
            dismissButton = {
                TextButton(
                    onClick = { showUpdateDialog = false },
                    enabled = !state.isDownloadingUpdate
                ) { Text("稍后再说") }
            }
        )
    }
}

@Composable
private fun EmptyWelcomePane(
    displayName: String,
    onQuickPrompt: (String) -> Unit,
    modifier: Modifier = Modifier
) {
    val suggestions = listOf(
        "查一下我所在城市今天和未来几天的天气",
        "帮我查明天从上海到北京的高铁余票",
        "今天 100 美元换人民币大概多少钱？",
        "联网帮我查一下最近热门的周末出行攻略",
        "帮我定一个明天早上 7 点半的出发闹钟"
    )
    Column(
        modifier = modifier.fillMaxWidth().padding(24.dp),
        verticalArrangement = Arrangement.Center
    ) {
        Text(
            text = "你好，${displayName.ifBlank { "家人" }}",
            style = MaterialTheme.typography.headlineMedium,
            fontWeight = FontWeight.Bold
        )
        Spacer(Modifier.height(6.dp))
        Text(
            text = "像聊天一样直接问我，支持拍照、语音、短视频；点右上角电话可进入免提语音通话，点齿轮进入个人设置。",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
        Spacer(Modifier.height(20.dp))
        suggestions.forEach { q ->
            Card(
                modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp).clickable { onQuickPrompt(q) },
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant)
            ) {
                Text(q, modifier = Modifier.padding(14.dp), style = MaterialTheme.typography.bodyMedium)
            }
        }
    }
}

@Composable
private fun ThinkingIndicatorRow(statusText: String, fontScale: Float) {
    var elapsedSec by remember { mutableStateOf(0) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(1000)
            elapsedSec += 1
        }
    }
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        modifier = Modifier.padding(vertical = 2.dp)
    ) {
        CircularProgressIndicator(
            modifier = Modifier.size(16.dp),
            strokeWidth = 2.dp,
            color = MaterialTheme.colorScheme.primary
        )
        Text(
            text = statusText.ifBlank { "AI 正在思考…" },
            fontSize = (14.5f * fontScale).sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            fontWeight = FontWeight.Medium
        )
        if (elapsedSec > 0) {
            Text(
                text = "${elapsedSec}s",
                fontSize = (12f * fontScale).sp,
                color = MaterialTheme.colorScheme.outline
            )
        }
    }
}

@Composable
private fun MessageBubble(
    msg: ChatMessageItem,
    fontScale: Float,
    isStreaming: Boolean,
    liveStatus: String?,
    isSpeaking: Boolean,
    onCopy: () -> Unit,
    onShare: () -> Unit,
    onSpeak: () -> Unit
) {
    val isUser = msg.role == "user"
    val bodySp = (15.5f * fontScale).sp
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = if (isUser) Arrangement.End else Arrangement.Start
    ) {
        Surface(
            color = if (isUser) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.surface,
            contentColor = if (isUser) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurface,
            shape = RoundedCornerShape(16.dp),
            tonalElevation = if (isUser) 0.dp else 2.dp,
            modifier = Modifier.widthIn(max = if (isUser) 310.dp else 348.dp)
        ) {
            Column(modifier = Modifier.padding(horizontal = 14.dp, vertical = 11.dp)) {
                if (msg.mediaSummary.isNotBlank()) {
                    Text(
                        text = msg.mediaSummary,
                        style = MaterialTheme.typography.labelSmall,
                        color = if (isUser) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.primary
                    )
                    Spacer(Modifier.height(4.dp))
                }
                if (isUser) {
                    Text(
                        text = msg.content,
                        fontSize = bodySp,
                        lineHeight = (23f * fontScale).sp
                    )
                } else if (msg.content.isBlank()) {
                    ThinkingIndicatorRow(
                        statusText = liveStatus ?: if (isStreaming) "AI 正在思考…" else "…",
                        fontScale = fontScale
                    )
                } else {
                    SelectionContainer {
                        MarkdownText(
                            markdown = msg.content,
                            fontScale = fontScale,
                            textColor = MaterialTheme.colorScheme.onSurface
                        )
                    }
                    if (isStreaming && !liveStatus.isNullOrBlank()) {
                        Spacer(Modifier.height(6.dp))
                        ThinkingIndicatorRow(statusText = liveStatus, fontScale = fontScale * 0.9f)
                    }
                }
                if (!isUser && msg.content.isNotBlank() && !isStreaming) {
                    Spacer(Modifier.height(6.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                        IconButton(onClick = onCopy, modifier = Modifier.size(28.dp)) {
                            Icon(Icons.Default.ContentCopy, contentDescription = "复制", modifier = Modifier.size(16.dp))
                        }
                        IconButton(onClick = onShare, modifier = Modifier.size(28.dp)) {
                            Icon(Icons.Default.Share, contentDescription = "分享给家人", modifier = Modifier.size(16.dp))
                        }
                        IconButton(onClick = onSpeak, modifier = Modifier.size(28.dp)) {
                            Icon(
                                if (isSpeaking) Icons.Default.Stop else Icons.AutoMirrored.Filled.VolumeUp,
                                contentDescription = "朗读",
                                modifier = Modifier.size(16.dp)
                            )
                        }
                    }
                }
            }
        }
    }
}

private fun copyToClipboard(context: Context, text: String) {
    val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
    cm.setPrimaryClip(ClipData.newPlainText("FamilyAgent", text))
    Toast.makeText(context, "已复制", Toast.LENGTH_SHORT).show()
}

private fun shareText(context: Context, text: String) {
    val intent = Intent(Intent.ACTION_SEND).apply {
        type = "text/plain"
        putExtra(Intent.EXTRA_TEXT, text)
    }
    context.startActivity(Intent.createChooser(intent, "分享给家人"))
}
