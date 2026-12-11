package com.familyagent.app.ui

import android.Manifest
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Call
import androidx.compose.material.icons.filled.CameraAlt
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.DirectionsBus
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.EditNote
import androidx.compose.material.icons.filled.Groups
import androidx.compose.material.icons.filled.Image
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.PersonAdd
import androidx.compose.material.icons.filled.Public
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Stop
import androidx.compose.material.icons.filled.Videocam
import androidx.compose.material.icons.filled.ZoomIn
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DrawerValue
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.InputChip
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalDrawerSheet
import androidx.compose.material3.ModalNavigationDrawer
import androidx.compose.material3.NavigationDrawerItem
import androidx.compose.material3.NavigationDrawerItemDefaults
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberDrawerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import com.familyagent.app.data.ChatMessageItem
import com.familyagent.app.data.ConversationItem
import com.familyagent.app.data.VoiceNoteRecorder
import com.familyagent.app.ui.theme.GlassCard
import com.familyagent.app.ui.theme.GlassCircleButton
import com.familyagent.app.ui.theme.LiquidGlassBackdrop
import com.familyagent.app.ui.theme.LiquidPrimaryButton
import com.familyagent.app.ui.theme.LiquidTokens
import com.familyagent.app.ui.theme.LiquidTopBar
import com.familyagent.app.ui.theme.liquidFillBrush
import com.familyagent.app.ui.theme.liquidRimBrush
import com.familyagent.app.ui.theme.liquidSapphireBrush
import com.familyagent.app.ui.theme.liquidTextFieldColors
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.io.File

@Composable
fun ChatScreen(
    vm: ChatViewModel,
    onOpenBus: () -> Unit,
    onOpenFamily: () -> Unit,
    onOpenMembers: () -> Unit,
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
    var isVoiceCancelling by remember { mutableStateOf(false) }
    var recordElapsedSec by remember { mutableIntStateOf(0) }
    val voiceRecorder = remember { VoiceNoteRecorder(context) }
    var pendingCameraUri by remember { mutableStateOf<Uri?>(null) }
    var pendingDeleteConv by remember { mutableStateOf<ConversationItem?>(null) }
    var showUpdateDialog by remember { mutableStateOf(false) }
    var imageViewerState by remember { mutableStateOf<Pair<List<ViewerImageItem>, Int>?>(null) }
    val cancelThresholdPx = with(LocalDensity.current) { 72.dp.toPx() }

    val imagePicker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) vm.addImageUri(uri)
    }
    val videoPicker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) vm.addVideoUri(uri)
    }
    val docPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) vm.addDocumentUri(uri)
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
                .onSuccess {
                    isVoiceCancelling = false
                    isRecordingVoice = true
                }
        } else {
            Toast.makeText(context, "需要麦克风权限才能发语音", Toast.LENGTH_SHORT).show()
        }
    }
    val multiPermLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { _ -> }

    LaunchedEffect(Unit) {
        val needed = buildList {
            if (ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_COARSE_LOCATION) != PackageManager.PERMISSION_GRANTED) {
                add(Manifest.permission.ACCESS_COARSE_LOCATION)
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
                ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
            ) {
                add(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
        if (needed.isNotEmpty()) {
            multiPermLauncher.launch(needed.toTypedArray())
        }
    }

    LaunchedEffect(state.sharedDraftText) {
        if (state.sharedDraftText.isNotBlank()) {
            inputText = state.sharedDraftText
            vm.consumeSharedDraftText()
        }
    }

    LaunchedEffect(isRecordingVoice) {
        if (isRecordingVoice) {
            recordElapsedSec = 0
            while (isRecordingVoice) {
                delay(1000)
                recordElapsedSec += 1
            }
        } else {
            recordElapsedSec = 0
        }
    }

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
        scrimColor = Color(0x470F172A),
        drawerContent = {
            ModalDrawerSheet(
                modifier = Modifier.widthIn(max = 312.dp),
                drawerContainerColor = Color(0xF2EEF4FC),
                drawerShape = RoundedCornerShape(topEnd = 28.dp, bottomEnd = 28.dp)
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .statusBarsPadding()
                        .navigationBarsPadding()
                        .padding(16.dp)
                ) {
                    Text(
                        text = "FamilyAgent",
                        fontSize = 22.sp,
                        fontWeight = FontWeight.ExtraBold,
                        color = LiquidTokens.InkPrimary
                    )
                    Text(
                        text = "${state.session.displayName} · ${state.activeModel.ifBlank { "未配置模型" }}",
                        style = MaterialTheme.typography.bodySmall,
                        color = LiquidTokens.InkMuted,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )

                    Spacer(Modifier.height(14.dp))
                    LiquidPrimaryButton(
                        onClick = {
                            vm.startNewConversation()
                            scope.launch { drawerState.close() }
                        },
                        height = 44.dp,
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Icon(Icons.Default.EditNote, contentDescription = null, modifier = Modifier.size(19.dp))
                        Spacer(Modifier.width(8.dp))
                        Text("开启新对话", fontWeight = FontWeight.Bold, fontSize = 14.5.sp)
                    }

                    Spacer(Modifier.height(12.dp))
                    OutlinedTextField(
                        value = state.historySearchQuery,
                        onValueChange = { vm.setHistorySearchQuery(it) },
                        placeholder = { Text("搜索历史对话…", style = MaterialTheme.typography.bodySmall) },
                        leadingIcon = { Icon(Icons.Default.Search, contentDescription = null, modifier = Modifier.size(18.dp), tint = LiquidTokens.InkMuted) },
                        trailingIcon = if (state.historySearchQuery.isNotBlank()) {
                            {
                                IconButton(onClick = { vm.setHistorySearchQuery("") }, modifier = Modifier.size(28.dp)) {
                                    Icon(Icons.Default.Close, contentDescription = "清空搜索", modifier = Modifier.size(16.dp))
                                }
                            }
                        } else null,
                        singleLine = true,
                        shape = RoundedCornerShape(999.dp),
                        colors = liquidTextFieldColors(),
                        modifier = Modifier.fillMaxWidth()
                    )

                    Spacer(Modifier.height(10.dp))
                    val filteredConvs = remember(state.conversations, state.historySearchQuery) {
                        val q = state.historySearchQuery.trim()
                        if (q.isBlank()) state.conversations
                        else state.conversations.filter { it.title.contains(q, ignoreCase = true) }
                    }
                    Text(
                        text = "我的历史对话 (${filteredConvs.size})",
                        style = MaterialTheme.typography.labelMedium,
                        color = LiquidTokens.InkMuted,
                        modifier = Modifier.padding(horizontal = 4.dp)
                    )
                    Spacer(Modifier.height(6.dp))

                    LazyColumn(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(5.dp)) {
                        if (filteredConvs.isEmpty()) {
                            item {
                                Text(
                                    if (state.historySearchQuery.isNotBlank()) "未找到包含「${state.historySearchQuery}」的对话。"
                                    else "暂无历史对话，发送消息后会自动记录在这里。",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = LiquidTokens.InkMuted,
                                    modifier = Modifier.padding(horizontal = 4.dp, vertical = 12.dp)
                                )
                            }
                        }
                        items(filteredConvs, key = { it.id }) { conv ->
                            val selected = conv.id == state.currentConvId
                            val itemShape = RoundedCornerShape(14.dp)
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(itemShape)
                                    .background(if (selected) Color.White.copy(alpha = 0.92f) else Color.White.copy(alpha = 0.42f))
                                    .border(
                                        width = 0.9.dp,
                                        color = if (selected) Color.White else Color.Transparent,
                                        shape = itemShape
                                    )
                                    .clickable {
                                        vm.selectConversation(conv.id)
                                        scope.launch { drawerState.close() }
                                    }
                                    .padding(horizontal = 12.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = conv.title,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    fontSize = 14.sp,
                                    color = if (selected) LiquidTokens.SapphireText else LiquidTokens.InkPrimary,
                                    fontWeight = if (selected) FontWeight.Bold else FontWeight.Normal,
                                    modifier = Modifier.weight(1f)
                                )
                                IconButton(
                                    onClick = { pendingDeleteConv = conv },
                                    modifier = Modifier.size(28.dp)
                                ) {
                                    Icon(Icons.Default.Delete, contentDescription = "删除对话", tint = LiquidTokens.InkMuted, modifier = Modifier.size(16.dp))
                                }
                            }
                        }
                    }

                    HorizontalDivider(modifier = Modifier.padding(vertical = 8.dp), color = LiquidTokens.Hairline)
                    val navColors = NavigationDrawerItemDefaults.colors(
                        unselectedContainerColor = Color.Transparent,
                        unselectedTextColor = LiquidTokens.InkPrimary,
                        unselectedIconColor = LiquidTokens.InkSecondary
                    )
                    NavigationDrawerItem(
                        label = { Text("实时公交看板", fontWeight = FontWeight.Medium) },
                        icon = { Icon(Icons.Default.DirectionsBus, contentDescription = null) },
                        selected = false,
                        colors = navColors,
                        onClick = {
                            scope.launch { drawerState.close() }
                            onOpenBus()
                        }
                    )
                    NavigationDrawerItem(
                        label = { Text("家庭共享记忆与行程", fontWeight = FontWeight.Medium) },
                        icon = { Icon(Icons.Default.Groups, contentDescription = null) },
                        selected = false,
                        colors = navColors,
                        onClick = {
                            scope.launch { drawerState.close() }
                            onOpenFamily()
                        }
                    )
                    if (state.session.effectiveCanInvite) {
                        NavigationDrawerItem(
                            label = { Text(if (state.session.isAdmin) "成员权限与拉人" else "邀请新成员", fontWeight = FontWeight.Medium) },
                            icon = { Icon(Icons.Default.PersonAdd, contentDescription = null) },
                            selected = false,
                            colors = navColors,
                            onClick = {
                                scope.launch { drawerState.close() }
                                onOpenMembers()
                            }
                        )
                    }
                    NavigationDrawerItem(
                        label = { Text("个人设置", fontWeight = FontWeight.Medium) },
                        icon = { Icon(Icons.Default.Settings, contentDescription = null) },
                        selected = false,
                        colors = navColors,
                        onClick = {
                            scope.launch { drawerState.close() }
                            onOpenSettings()
                        }
                    )
                }
            }
        }
    ) {
        LiquidGlassBackdrop {
            Scaffold(
                containerColor = Color.Transparent,
                snackbarHost = { SnackbarHost(snackbarHost) },
                topBar = {
                    val headerTitle = if (state.currentConvId == null) "FamilyAgent"
                    else state.currentConvTitle.ifBlank { "FamilyAgent" }
                    LiquidTopBar(
                        title = headerTitle,
                        navigation = {
                            GlassCircleButton(onClick = { scope.launch { drawerState.open() } }, size = 36.dp) {
                                Icon(Icons.Default.Menu, contentDescription = "历史对话与菜单", modifier = Modifier.size(19.dp))
                            }
                        },
                        actions = {
                            GlassCircleButton(onClick = onOpenBus, size = 35.dp) {
                                Icon(Icons.Default.DirectionsBus, contentDescription = "实时公交看板", modifier = Modifier.size(18.dp))
                            }
                            if (state.messages.isNotEmpty()) {
                                GlassCircleButton(onClick = { vm.startNewConversation() }, size = 35.dp) {
                                    Icon(Icons.Default.EditNote, contentDescription = "新建对话", modifier = Modifier.size(18.dp))
                                }
                            }
                            GlassCircleButton(onClick = onOpenVoiceCall, size = 35.dp) {
                                Icon(Icons.Default.Call, contentDescription = "免提语音通话", modifier = Modifier.size(18.dp))
                            }
                            GlassCircleButton(onClick = onOpenSettings, size = 35.dp) {
                                Icon(Icons.Default.Settings, contentDescription = "个人设置", modifier = Modifier.size(18.dp))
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
                        Surface(
                            color = Color(0xCCFEF3C7),
                            shape = RoundedCornerShape(16.dp),
                            border = BorderStroke(0.8.dp, Color(0x80F59E0B)),
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 4.dp)
                        ) {
                            Text(
                                text = "💡 ${state.budgetWarning}",
                                style = MaterialTheme.typography.bodySmall,
                                color = Color(0xFF92400E),
                                modifier = Modifier.padding(horizontal = 14.dp, vertical = 7.dp)
                            )
                        }
                    }

                    val availUpdate = state.updateInfo
                    if (availUpdate != null && availUpdate.hasUpdate && !state.updateBannerDismissed) {
                        GlassCard(
                            onClick = { showUpdateDialog = true },
                            highlighted = true,
                            shape = RoundedCornerShape(18.dp),
                            elevation = 6.dp,
                            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 8.dp),
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 4.dp)
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Text(
                                    text = "🎉 发现新版本 ${availUpdate.latestVersion}，点击查看更新",
                                    style = MaterialTheme.typography.labelMedium,
                                    color = LiquidTokens.SapphireText,
                                    fontWeight = FontWeight.SemiBold,
                                    modifier = Modifier.weight(1f)
                                )
                                IconButton(
                                    onClick = { vm.dismissUpdateBanner() },
                                    modifier = Modifier.size(24.dp)
                                ) {
                                    Icon(Icons.Default.Close, contentDescription = "稍后提醒", modifier = Modifier.size(15.dp))
                                }
                            }
                        }
                    }

                    if (!state.isStreaming && !state.statusBanner.isNullOrBlank()) {
                        Text(
                            text = state.statusBanner!!,
                            style = MaterialTheme.typography.labelMedium,
                            color = LiquidTokens.SapphireText,
                            modifier = Modifier.padding(horizontal = 20.dp, vertical = 4.dp)
                        )
                    }

                    if (state.messages.isEmpty()) {
                        if (state.prefs.careMode) {
                            CareModeWelcomePane(
                                displayName = state.session.displayName,
                                onVoiceCall = onOpenVoiceCall,
                                onOpenBus = onOpenBus,
                                onQuickCamera = {
                                    val (_, uri) = vm.mediaHelper.createCameraImageFile()
                                    pendingCameraUri = uri
                                    cameraLauncher.launch(uri)
                                },
                                onQuickPrompt = { prompt -> vm.sendMessage(prompt) },
                                modifier = Modifier.weight(1f)
                            )
                        } else {
                            EmptyWelcomePane(
                                displayName = state.session.displayName,
                                onQuickPrompt = { prompt -> vm.sendMessage(prompt) },
                                modifier = Modifier.weight(1f)
                            )
                        }
                    } else {
                        LazyColumn(
                            state = listState,
                            modifier = Modifier.weight(1f).fillMaxWidth(),
                            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 10.dp),
                            verticalArrangement = Arrangement.spacedBy(14.dp)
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
                                    },
                                    onRegenerate = { vm.regenerateAssistantMessage(msg.id) },
                                    onEditUser = {
                                        inputText = msg.content
                                        Toast.makeText(context, "已填入输入框，修改后可重新发送", Toast.LENGTH_SHORT).show()
                                    },
                                    onUndoMemory = { memId -> vm.undoSavedMemory(msg.id, memId) },
                                    onPreviewImage = { tappedPath ->
                                        val gallery = state.messages
                                            .filter { it.localImagePath.isNotBlank() && File(it.localImagePath).exists() }
                                            .map { m ->
                                                ViewerImageItem(
                                                    path = m.localImagePath,
                                                    title = if (m.role == "user") "我发送的图片" else "AI 生成图片"
                                                )
                                            }
                                        val idx = gallery.indexOfFirst { it.path == tappedPath }
                                        if (idx >= 0) {
                                            imageViewerState = gallery to idx
                                        } else {
                                            imageViewerState = listOf(
                                                ViewerImageItem(
                                                    path = tappedPath,
                                                    title = if (msg.role == "user") "我发送的图片" else "AI 生成图片"
                                                )
                                            ) to 0
                                        }
                                    },
                                    onRetryLoadImage = { remotePath ->
                                        vm.retryLoadGeneratedImage(msg.id, remotePath)
                                    }
                                )
                            }
                        }
                    }

                    if (state.pendingAttachments.isNotEmpty()) {
                        LazyRow(
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 4.dp),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            items(state.pendingAttachments, key = { it.file.absolutePath }) { att ->
                                if (att.mimeType.startsWith("image/")) {
                                    PendingImageThumb(
                                        filePath = att.file.absolutePath,
                                        displayName = att.displayName,
                                        onPreview = {
                                            val imgs = state.pendingAttachments
                                                .filter { it.mimeType.startsWith("image/") && it.file.exists() }
                                                .map { ViewerImageItem(it.file.absolutePath, it.displayName) }
                                            val idx = imgs.indexOfFirst { it.path == att.file.absolutePath }.coerceAtLeast(0)
                                            if (imgs.isNotEmpty()) imageViewerState = imgs to idx
                                        },
                                        onRemove = { vm.removeAttachment(att) }
                                    )
                                } else {
                                    InputChip(
                                        selected = true,
                                        onClick = { vm.removeAttachment(att) },
                                        shape = RoundedCornerShape(999.dp),
                                        label = { Text(att.displayName.take(18)) },
                                        trailingIcon = { Icon(Icons.Default.Close, contentDescription = "移除", modifier = Modifier.size(16.dp)) }
                                    )
                                }
                            }
                        }
                    }

                    if (showMediaTray) {
                        LazyRow(
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 4.dp),
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            item {
                                AssistChip(
                                    onClick = {
                                        showMediaTray = false
                                        val (_, uri) = vm.mediaHelper.createCameraImageFile()
                                        pendingCameraUri = uri
                                        cameraLauncher.launch(uri)
                                    },
                                    shape = RoundedCornerShape(999.dp),
                                    label = { Text("拍照问") },
                                    leadingIcon = { Icon(Icons.Default.CameraAlt, contentDescription = null, modifier = Modifier.size(17.dp)) }
                                )
                            }
                            item {
                                AssistChip(
                                    onClick = {
                                        showMediaTray = false
                                        imagePicker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly))
                                    },
                                    shape = RoundedCornerShape(999.dp),
                                    label = { Text("相册图片") },
                                    leadingIcon = { Icon(Icons.Default.Image, contentDescription = null, modifier = Modifier.size(17.dp)) }
                                )
                            }
                            item {
                                AssistChip(
                                    onClick = {
                                        showMediaTray = false
                                        docPicker.launch(
                                            arrayOf("application/pdf", "text/plain", "text/markdown", "text/csv", "application/json")
                                        )
                                    },
                                    shape = RoundedCornerShape(999.dp),
                                    label = { Text("PDF/文档") },
                                    leadingIcon = { Icon(Icons.Default.Description, contentDescription = null, modifier = Modifier.size(17.dp)) }
                                )
                            }
                            item {
                                AssistChip(
                                    onClick = {
                                        showMediaTray = false
                                        videoPicker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.VideoOnly))
                                    },
                                    shape = RoundedCornerShape(999.dp),
                                    label = { Text("短视频(≤${state.maxVideoSeconds}s)") },
                                    leadingIcon = { Icon(Icons.Default.Videocam, contentDescription = null, modifier = Modifier.size(17.dp)) }
                                )
                            }
                        }
                    }

                    // Floating two-tier Apple iOS 26 Liquid Glass composer dock
                    val dockShape = RoundedCornerShape(26.dp)
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .navigationBarsPadding()
                            .padding(horizontal = 12.dp, vertical = 10.dp)
                            .shadow(
                                elevation = 16.dp,
                                shape = dockShape,
                                ambientColor = LiquidTokens.ShadowCool,
                                spotColor = LiquidTokens.ShadowCool,
                                clip = false
                            )
                            .clip(dockShape)
                            .background(liquidFillBrush(highlighted = false, alphaBoost = 0.04f))
                            .border(1.1.dp, liquidRimBrush(strong = true), dockShape)
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        // Top pill tool row ("+" circular glass button + "全网搜索" capsule chip)
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            GlassCircleButton(
                                onClick = { showMediaTray = !showMediaTray },
                                size = 32.dp,
                                active = showMediaTray
                            ) {
                                Icon(
                                    if (showMediaTray) Icons.Default.Close else Icons.Default.Add,
                                    contentDescription = "更多输入",
                                    modifier = Modifier.size(18.dp)
                                )
                            }
                            val webShape = RoundedCornerShape(999.dp)
                            Row(
                                modifier = Modifier
                                    .clip(webShape)
                                    .background(
                                        if (state.webSearchOnly) LiquidTokens.SapphireSoft
                                        else Color.White.copy(alpha = 0.72f)
                                    )
                                    .border(
                                        0.9.dp,
                                        if (state.webSearchOnly) LiquidTokens.SapphireStart.copy(alpha = 0.5f)
                                        else Color(0x5294A9C4),
                                        webShape
                                    )
                                    .clickable { vm.toggleWebSearchOnly() }
                                    .padding(horizontal = 11.dp, vertical = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                Icon(
                                    Icons.Default.Public,
                                    contentDescription = "切换全网搜索",
                                    tint = if (state.webSearchOnly) LiquidTokens.SapphireEnd else LiquidTokens.InkSecondary,
                                    modifier = Modifier.size(15.dp)
                                )
                                Text(
                                    text = "全网搜索",
                                    fontSize = 12.5.sp,
                                    fontWeight = if (state.webSearchOnly) FontWeight.Bold else FontWeight.Medium,
                                    color = if (state.webSearchOnly) LiquidTokens.SapphireText else LiquidTokens.InkSecondary
                                )
                            }
                        }

                        // Bottom airy input line + glowing sapphire Mic / Send / Stop orb
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.Bottom,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            if (isRecordingVoice) {
                                Surface(
                                    color = if (isVoiceCancelling) LiquidTokens.CoralEnd else Color(0xFFFEE2E2),
                                    shape = RoundedCornerShape(18.dp),
                                    modifier = Modifier.weight(1f).clickable {
                                        isRecordingVoice = false
                                        isVoiceCancelling = false
                                        val att = voiceRecorder.stopAndGetAttachment()
                                        if (att != null) {
                                            vm.sendMessage(text = "", extraAttachments = listOf(att))
                                        }
                                    }
                                ) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 10.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.SpaceBetween
                                    ) {
                                        Text(
                                            text = if (isVoiceCancelling) "⬆️ 松开手指即可取消"
                                            else "🎙️ 录音 ${recordElapsedSec}s · 松开或点击发送",
                                            color = if (isVoiceCancelling) Color.White else Color(0xFF991B1B),
                                            fontWeight = FontWeight.SemiBold,
                                            fontSize = 14.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f)
                                        )
                                        if (!isVoiceCancelling) {
                                            Text(
                                                text = "取消",
                                                color = LiquidTokens.CoralEnd,
                                                fontWeight = FontWeight.Bold,
                                                modifier = Modifier.clickable {
                                                    voiceRecorder.stopAndDiscard()
                                                    isRecordingVoice = false
                                                    isVoiceCancelling = false
                                                    Toast.makeText(context, "已取消录音", Toast.LENGTH_SHORT).show()
                                                }.padding(start = 8.dp)
                                            )
                                        }
                                    }
                                }
                            } else {
                                Box(
                                    modifier = Modifier
                                        .weight(1f)
                                        .heightIn(min = 38.dp, max = 112.dp)
                                        .padding(horizontal = 4.dp, vertical = 8.dp),
                                    contentAlignment = Alignment.CenterStart
                                ) {
                                    if (inputText.isEmpty()) {
                                        Text(
                                            text = if (state.webSearchOnly) "联网模式：输入想查的最新信息…" else "给 FamilyAgent 发送消息…",
                                            fontSize = 15.5.sp,
                                            color = LiquidTokens.InkMuted
                                        )
                                    }
                                    BasicTextField(
                                        value = inputText,
                                        onValueChange = { inputText = it },
                                        textStyle = TextStyle(
                                            fontSize = 15.5.sp,
                                            lineHeight = 22.sp,
                                            color = LiquidTokens.InkPrimary
                                        ),
                                        cursorBrush = SolidColor(LiquidTokens.SapphireEnd),
                                        maxLines = 4,
                                        modifier = Modifier.fillMaxWidth()
                                    )
                                }
                            }

                            if (state.isStreaming) {
                                GlassCircleButton(
                                    onClick = { vm.stopStreaming() },
                                    size = 40.dp,
                                    accentBrush = Brush.linearGradient(listOf(LiquidTokens.CoralStart, LiquidTokens.CoralEnd)),
                                    contentTint = Color.White
                                ) {
                                    Icon(Icons.Default.Stop, contentDescription = "停止生成", modifier = Modifier.size(20.dp))
                                }
                            } else if (inputText.isBlank() && state.pendingAttachments.isEmpty()) {
                                Box(
                                    modifier = Modifier
                                        .size(40.dp)
                                        .shadow(
                                            elevation = 8.dp,
                                            shape = CircleShape,
                                            ambientColor = LiquidTokens.ShadowSapphire,
                                            spotColor = LiquidTokens.ShadowSapphire
                                        )
                                        .clip(CircleShape)
                                        .background(
                                            if (isRecordingVoice) Brush.linearGradient(listOf(LiquidTokens.CoralStart, LiquidTokens.CoralEnd))
                                            else liquidSapphireBrush()
                                        )
                                        .border(
                                            1.dp,
                                            Brush.verticalGradient(listOf(Color.White.copy(alpha = 0.55f), Color.White.copy(alpha = 0.1f))),
                                            CircleShape
                                        )
                                        .pointerInput(Unit) {
                                            awaitEachGesture {
                                                val down = awaitFirstDown(requireUnconsumed = false)
                                                if (ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
                                                    audioPermLauncher.launch(Manifest.permission.RECORD_AUDIO)
                                                    return@awaitEachGesture
                                                }
                                                if (isRecordingVoice) {
                                                    isRecordingVoice = false
                                                    isVoiceCancelling = false
                                                    val att = voiceRecorder.stopAndGetAttachment()
                                                    if (att != null) {
                                                        vm.sendMessage(text = "", extraAttachments = listOf(att))
                                                    }
                                                    return@awaitEachGesture
                                                }
                                                val downTime = System.currentTimeMillis()
                                                val startY = down.position.y
                                                val started = runCatching { voiceRecorder.start() }.isSuccess
                                                if (!started) return@awaitEachGesture
                                                isRecordingVoice = true
                                                isVoiceCancelling = false

                                                while (true) {
                                                    val event = awaitPointerEvent()
                                                    val change = event.changes.firstOrNull { it.id == down.id }
                                                    if (change == null || !change.pressed) {
                                                        val heldMs = System.currentTimeMillis() - downTime
                                                        if (isVoiceCancelling) {
                                                            voiceRecorder.stopAndDiscard()
                                                            isRecordingVoice = false
                                                            isVoiceCancelling = false
                                                            Toast.makeText(context, "已取消录音", Toast.LENGTH_SHORT).show()
                                                        } else if (heldMs >= 450L) {
                                                            isRecordingVoice = false
                                                            val att = voiceRecorder.stopAndGetAttachment()
                                                            if (att != null) {
                                                                vm.sendMessage(text = "", extraAttachments = listOf(att))
                                                            } else {
                                                                Toast.makeText(context, "说话时间太短，请按住多说一会", Toast.LENGTH_SHORT).show()
                                                            }
                                                        }
                                                        break
                                                    } else {
                                                        val dy = change.position.y - startY
                                                        isVoiceCancelling = dy < -cancelThresholdPx
                                                    }
                                                }
                                            }
                                        },
                                    contentAlignment = Alignment.Center
                                ) {
                                    Icon(
                                        Icons.Default.Mic,
                                        contentDescription = "按住说话，上滑取消",
                                        tint = Color.White,
                                        modifier = Modifier.size(20.dp)
                                    )
                                }
                            } else if (!isRecordingVoice) {
                                GlassCircleButton(
                                    onClick = {
                                        val txt = inputText
                                        inputText = ""
                                        showMediaTray = false
                                        vm.sendMessage(txt)
                                    },
                                    size = 40.dp,
                                    accentBrush = liquidSapphireBrush(),
                                    contentTint = Color.White
                                ) {
                                    Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "发送", modifier = Modifier.size(18.dp))
                                }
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
            containerColor = Color(0xF5F7FAFE),
            shape = RoundedCornerShape(26.dp),
            title = { Text("确认删除这条对话？", fontWeight = FontWeight.Bold) },
            text = { Text("将从手机历史列表中移除「${target.title}」。仅清理手机端显示，确认继续删除吗？") },
            confirmButton = {
                Button(
                    onClick = {
                        vm.deleteConversation(target.id)
                        pendingDeleteConv = null
                    },
                    shape = RoundedCornerShape(999.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = LiquidTokens.CoralEnd, contentColor = Color.White)
                ) { Text("确认删除") }
            },
            dismissButton = { TextButton(onClick = { pendingDeleteConv = null }) { Text("取消") } }
        )
    }

    val dialogUpd = state.updateInfo
    if (showUpdateDialog && dialogUpd != null && dialogUpd.hasUpdate) {
        AlertDialog(
            onDismissRequest = { if (!state.isDownloadingUpdate) showUpdateDialog = false },
            containerColor = Color(0xF5F7FAFE),
            shape = RoundedCornerShape(26.dp),
            title = { Text("发现新版本 ${dialogUpd.latestVersion}", fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        "当前 v${dialogUpd.currentVersion} → 最新 ${dialogUpd.latestVersion}" +
                            if (dialogUpd.apkSize > 0) "（约 ${"%.2f".format(dialogUpd.apkSize / 1048576.0)} MB）" else "",
                        style = MaterialTheme.typography.bodySmall,
                        color = LiquidTokens.SapphireText,
                        fontWeight = FontWeight.SemiBold
                    )
                    if (dialogUpd.releaseNotes.isNotBlank()) {
                        Text(dialogUpd.releaseNotes.take(400), style = MaterialTheme.typography.bodySmall)
                    }
                    if (state.isDownloadingUpdate || state.updateDownloadLabel.isNotBlank()) {
                        Text(state.updateDownloadLabel, style = MaterialTheme.typography.labelSmall)
                        LinearProgressIndicator(
                            progress = { (state.updateDownloadPercent / 100f).coerceIn(0f, 1f) },
                            modifier = Modifier.fillMaxWidth().height(8.dp).clip(RoundedCornerShape(999.dp))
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
                    shape = RoundedCornerShape(999.dp),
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

    imageViewerState?.let { (imgs, startIdx) ->
        ImageViewerDialog(
            images = imgs,
            initialIndex = startIdx,
            onDismiss = { imageViewerState = null }
        )
    }
}

@Composable
private fun PendingImageThumb(
    filePath: String,
    displayName: String,
    onPreview: () -> Unit,
    onRemove: () -> Unit
) {
    val thumb by produceState<DecodedImageInfo?>(initialValue = null, key1 = filePath) {
        value = loadDecodedImageBitmap(filePath, maxDimensionPx = 240)
    }
    Box(modifier = Modifier.size(62.dp)) {
        val shape = RoundedCornerShape(14.dp)
        Box(
            modifier = Modifier
                .fillMaxSize()
                .clip(shape)
                .background(Color.White.copy(alpha = 0.72f))
                .border(1.dp, liquidRimBrush(strong = true), shape)
                .clickable(onClick = onPreview),
            contentAlignment = Alignment.Center
        ) {
            if (thumb != null) {
                Image(
                    bitmap = thumb!!.bitmap,
                    contentDescription = displayName,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.fillMaxSize()
                )
            } else {
                Icon(Icons.Default.Image, contentDescription = displayName, tint = LiquidTokens.InkMuted, modifier = Modifier.size(22.dp))
            }
        }
        Box(
            modifier = Modifier
                .align(Alignment.TopEnd)
                .padding(3.dp)
                .size(20.dp)
                .clip(CircleShape)
                .background(Color(0xB8101622))
                .clickable(onClick = onRemove),
            contentAlignment = Alignment.Center
        ) {
            Icon(Icons.Default.Close, contentDescription = "移除图片", tint = Color.White, modifier = Modifier.size(13.dp))
        }
    }
}

@Composable
private fun CareModeWelcomePane(
    displayName: String,
    onVoiceCall: () -> Unit,
    onOpenBus: () -> Unit,
    onQuickCamera: () -> Unit,
    onQuickPrompt: (String) -> Unit,
    modifier: Modifier = Modifier
) {
    Column(
        modifier = modifier
            .fillMaxWidth()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 20.dp, vertical = 18.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(18.dp)
    ) {
        Text(
            text = "你好，${displayName.ifBlank { "家人" }}",
            fontSize = 30.sp,
            fontWeight = FontWeight.ExtraBold,
            color = LiquidTokens.InkPrimary,
            textAlign = TextAlign.Center
        )
        Text(
            text = "不用打字，直接点下面玻璃圆钮开口问我",
            fontSize = 17.sp,
            color = LiquidTokens.InkSecondary,
            textAlign = TextAlign.Center
        )

        Box(
            modifier = Modifier
                .size(164.dp)
                .clip(CircleShape)
                .background(Color(0x280A84FF))
                .border(1.2.dp, Color.White.copy(alpha = 0.75f), CircleShape),
            contentAlignment = Alignment.Center
        ) {
            Column(
                modifier = Modifier
                    .size(140.dp)
                    .shadow(18.dp, CircleShape, ambientColor = LiquidTokens.ShadowSapphire, spotColor = LiquidTokens.ShadowSapphire)
                    .clip(CircleShape)
                    .background(Brush.linearGradient(listOf(Color(0xFF56B0FF), LiquidTokens.SapphireStart, LiquidTokens.SapphireEnd)))
                    .border(
                        1.5.dp,
                        Brush.verticalGradient(listOf(Color.White.copy(alpha = 0.72f), Color.White.copy(alpha = 0.14f))),
                        CircleShape
                    )
                    .clickable(onClick = onVoiceCall),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center
            ) {
                Icon(Icons.Default.Mic, contentDescription = "开始语音对话", tint = Color.White, modifier = Modifier.size(50.dp))
                Spacer(Modifier.height(6.dp))
                Text("点我说话", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = Color.White)
            }
        }

        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            CareQuickCard(
                emoji = "🌤️",
                title = "查今天天气",
                subtitle = "穿衣带伞提醒",
                modifier = Modifier.weight(1f),
                onClick = { onQuickPrompt("查一下我所在城市今天和明天的天气，并告诉我需要怎么穿衣") }
            )
            CareQuickCard(
                emoji = "📷",
                title = "拍照识药盒",
                subtitle = "对准一拍就能念",
                modifier = Modifier.weight(1f),
                onClick = onQuickCamera
            )
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            CareQuickCard(
                emoji = "🚌",
                title = "查附近公交车",
                subtitle = "最近站台与班次",
                modifier = Modifier.weight(1f),
                onClick = onOpenBus
            )
            CareQuickCard(
                emoji = "⏰",
                title = "定闹钟提醒",
                subtitle = "吃药煲汤不怕忘",
                modifier = Modifier.weight(1f),
                onClick = { onQuickPrompt("帮我定一个明天早上 8 点的闹钟，提醒吃药") }
            )
        }
    }
}

@Composable
private fun CareQuickCard(
    emoji: String,
    title: String,
    subtitle: String,
    modifier: Modifier = Modifier,
    onClick: () -> Unit
) {
    GlassCard(
        onClick = onClick,
        shape = RoundedCornerShape(24.dp),
        highlighted = true,
        elevation = 10.dp,
        contentPadding = PaddingValues(16.dp),
        modifier = modifier.height(118.dp)
    ) {
        Column(modifier = Modifier.fillMaxSize(), verticalArrangement = Arrangement.Center) {
            Text(text = emoji, fontSize = 27.sp)
            Spacer(Modifier.height(5.dp))
            Text(text = title, fontSize = 18.sp, fontWeight = FontWeight.Bold, color = LiquidTokens.InkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(text = subtitle, fontSize = 13.sp, color = LiquidTokens.InkSecondary, maxLines = 1)
        }
    }
}

@Composable
private fun EmptyWelcomePane(
    displayName: String,
    onQuickPrompt: (String) -> Unit,
    modifier: Modifier = Modifier
) {
    val suggestions = listOf(
        "🌤️  查一下我所在城市今天和未来几天的天气" to "查一下我所在城市今天和未来几天的天气",
        "🚄  帮我查明天从上海到北京的高铁余票" to "帮我查明天从上海到北京的高铁余票",
        "💱  今天 100 美元换人民币大概多少钱？" to "今天 100 美元换人民币大概多少钱？",
        "⏰  帮我定一个明天早上 7 点半的出发闹钟" to "帮我定一个明天早上 7 点半的出发闹钟"
    )
    Column(
        modifier = modifier
            .fillMaxWidth()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 20.dp, vertical = 20.dp),
        verticalArrangement = Arrangement.Center
    ) {
        Text(
            text = "你好，${displayName.ifBlank { "家人" }}",
            fontSize = 30.sp,
            fontWeight = FontWeight.ExtraBold,
            color = LiquidTokens.InkPrimary
        )
        Spacer(Modifier.height(6.dp))
        Text(
            text = "随时发文字、拍照、PDF 或按住语音提问；点顶栏公交查看附近实时班次，点电话开启免提对话。",
            style = MaterialTheme.typography.bodyMedium,
            lineHeight = 22.sp,
            color = LiquidTokens.InkSecondary
        )
        Spacer(Modifier.height(22.dp))
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            suggestions.forEach { (label, prompt) ->
                GlassCard(
                    onClick = { onQuickPrompt(prompt) },
                    shape = RoundedCornerShape(18.dp),
                    elevation = 7.dp,
                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 14.dp),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Text(
                        text = label,
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.Medium,
                        color = LiquidTokens.InkPrimary
                    )
                }
            }
        }
    }
}

@Composable
private fun ThinkingIndicatorRow(statusText: String, fontScale: Float) {
    var elapsedSec by remember { mutableIntStateOf(0) }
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
            color = LiquidTokens.SapphireEnd
        )
        Text(
            text = statusText.ifBlank { "AI 正在思考…" },
            fontSize = (14.5f * fontScale).sp,
            color = LiquidTokens.InkSecondary,
            fontWeight = FontWeight.Medium
        )
        if (elapsedSec > 0) {
            Text(
                text = "${elapsedSec}s",
                fontSize = (12f * fontScale).sp,
                color = LiquidTokens.InkMuted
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
    onSpeak: () -> Unit,
    onRegenerate: () -> Unit,
    onEditUser: () -> Unit,
    onUndoMemory: (String) -> Unit,
    onPreviewImage: (String) -> Unit,
    onRetryLoadImage: (String) -> Unit
) {
    val isUser = msg.role == "user"
    val bodySp = (15.5f * fontScale).sp
    val thumbInfo by produceState<DecodedImageInfo?>(initialValue = null, key1 = msg.localImagePath) {
        value = if (msg.localImagePath.isBlank()) null
        else loadDecodedImageBitmap(msg.localImagePath, maxDimensionPx = 1080)
    }
    Column(
        modifier = Modifier.fillMaxWidth(),
        horizontalAlignment = if (isUser) Alignment.End else Alignment.Start
    ) {
        val bubbleShape = if (isUser) {
            RoundedCornerShape(topStart = 22.dp, topEnd = 22.dp, bottomStart = 22.dp, bottomEnd = 6.dp)
        } else {
            RoundedCornerShape(topStart = 22.dp, topEnd = 22.dp, bottomStart = 8.dp, bottomEnd = 22.dp)
        }
        val bubbleModifier = if (isUser) {
            Modifier
                .widthIn(max = 304.dp)
                .shadow(10.dp, bubbleShape, ambientColor = LiquidTokens.ShadowSapphire, spotColor = LiquidTokens.ShadowSapphire)
                .clip(bubbleShape)
                .background(liquidSapphireBrush())
                .border(
                    1.dp,
                    Brush.verticalGradient(listOf(Color.White.copy(alpha = 0.48f), Color.White.copy(alpha = 0.08f))),
                    bubbleShape
                )
        } else {
            Modifier
                .widthIn(max = 348.dp)
                .shadow(12.dp, bubbleShape, ambientColor = LiquidTokens.ShadowCool, spotColor = LiquidTokens.ShadowCool)
                .clip(bubbleShape)
                .background(liquidFillBrush(highlighted = false, alphaBoost = 0.04f))
                .border(1.dp, liquidRimBrush(strong = true), bubbleShape)
        }

        Column(modifier = bubbleModifier.padding(horizontal = 16.dp, vertical = 12.dp)) {
            if (!isUser && msg.savedMemoryId.isNotBlank() && !isStreaming) {
                Row(modifier = Modifier.fillMaxWidth().padding(bottom = 6.dp), horizontalArrangement = Arrangement.End) {
                    BubbleActionPill(
                        label = "已记住：${msg.savedMemoryTitle.ifBlank { "记忆" }.take(8)} · 撤销",
                        onClick = { onUndoMemory(msg.savedMemoryId) },
                        tint = LiquidTokens.SapphireText
                    )
                }
            }
            if (thumbInfo != null) {
                val img = thumbInfo!!
                val ratio = if (img.origWidth > 0 && img.origHeight > 0) {
                    (img.origWidth.toFloat() / img.origHeight.toFloat()).coerceIn(0.68f, 2.1f)
                } else 1.25f
                val imgShape = RoundedCornerShape(14.dp)
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = if (isUser) 240.dp else 320.dp)
                        .aspectRatio(ratio, matchHeightConstraintsFirst = false)
                        .clip(imgShape)
                        .background(if (isUser) Color.Black.copy(alpha = 0.14f) else Color(0x180F172A))
                        .clickable { onPreviewImage(msg.localImagePath) }
                ) {
                    Image(
                        bitmap = img.bitmap,
                        contentDescription = if (isUser) "已发送图片" else "AI 生成图片",
                        contentScale = ContentScale.Crop,
                        modifier = Modifier.fillMaxSize()
                    )
                    Row(
                        modifier = Modifier
                            .align(Alignment.BottomEnd)
                            .padding(7.dp)
                            .clip(RoundedCornerShape(999.dp))
                            .background(Color(0x9A0D1422))
                            .padding(horizontal = 8.dp, vertical = 3.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(3.dp)
                    ) {
                        Icon(
                            Icons.Default.ZoomIn,
                            contentDescription = null,
                            tint = Color.White,
                            modifier = Modifier.size(12.dp)
                        )
                        Text("放大查看", color = Color.White, fontSize = 10.5.sp, fontWeight = FontWeight.Medium)
                    }
                }
                Spacer(Modifier.height(6.dp))
            } else if (!isUser && msg.remoteImagePath.isNotBlank()) {
                var showRetry by remember(msg.remoteImagePath) { mutableStateOf(false) }
                LaunchedEffect(msg.remoteImagePath) {
                    showRetry = false
                    delay(6000)
                    showRetry = true
                }
                val boxShape = RoundedCornerShape(14.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(boxShape)
                        .background(Color.White.copy(alpha = 0.55f))
                        .border(0.8.dp, Color(0x3394A9C4), boxShape)
                        .clickable(enabled = showRetry) {
                            showRetry = false
                            onRetryLoadImage(msg.remoteImagePath)
                        }
                        .padding(horizontal = 14.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    if (!showRetry) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = LiquidTokens.SapphireEnd
                        )
                        Text(
                            text = "正在加载生成图片…",
                            style = MaterialTheme.typography.labelMedium,
                            color = LiquidTokens.SapphireText
                        )
                    } else {
                        Icon(
                            Icons.Default.Refresh,
                            contentDescription = "重新加载图片",
                            tint = LiquidTokens.SapphireText,
                            modifier = Modifier.size(18.dp)
                        )
                        Text(
                            text = "图片加载较慢，点击重新加载",
                            style = MaterialTheme.typography.labelMedium,
                            color = LiquidTokens.SapphireText
                        )
                    }
                }
                Spacer(Modifier.height(6.dp))
            }
            if (msg.mediaSummary.isNotBlank()) {
                Text(
                    text = msg.mediaSummary,
                    style = MaterialTheme.typography.labelSmall,
                    color = if (isUser) Color.White.copy(alpha = 0.88f) else LiquidTokens.SapphireText
                )
                Spacer(Modifier.height(4.dp))
            }
            if (isUser) {
                Text(
                    text = msg.content,
                    fontSize = bodySp,
                    lineHeight = (23f * fontScale).sp,
                    color = Color.White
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
                        textColor = LiquidTokens.InkPrimary
                    )
                }
                if (isStreaming && !liveStatus.isNullOrBlank()) {
                    Spacer(Modifier.height(6.dp))
                    ThinkingIndicatorRow(statusText = liveStatus, fontScale = fontScale * 0.9f)
                }
            }
            if (!isUser && msg.content.isNotBlank() && !isStreaming) {
                Spacer(Modifier.height(10.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    BubbleActionPill(icon = Icons.Default.ContentCopy, label = "复制", onClick = onCopy)
                    BubbleActionPill(icon = Icons.Default.Share, label = "分享", onClick = onShare)
                    BubbleActionPill(
                        icon = if (isSpeaking) Icons.Default.Stop else Icons.AutoMirrored.Filled.VolumeUp,
                        label = if (isSpeaking) "停止" else "朗读",
                        onClick = onSpeak
                    )
                    BubbleActionPill(icon = Icons.Default.Refresh, label = "重答", onClick = onRegenerate)
                }
            }
        }
        if (isUser && msg.content.isNotBlank() && msg.content != "（发送了多媒体消息）" && !isStreaming) {
            Row(horizontalArrangement = Arrangement.End, modifier = Modifier.padding(top = 3.dp, end = 4.dp)) {
                IconButton(onClick = onEditUser, modifier = Modifier.size(24.dp)) {
                    Icon(Icons.Default.Edit, contentDescription = "编辑重发", tint = LiquidTokens.InkMuted, modifier = Modifier.size(14.dp))
                }
            }
        }
    }
}

@Composable
private fun BubbleActionPill(
    label: String,
    onClick: () -> Unit,
    icon: ImageVector? = null,
    tint: Color = LiquidTokens.InkSecondary
) {
    val shape = RoundedCornerShape(999.dp)
    Row(
        modifier = Modifier
            .clip(shape)
            .background(Color.White.copy(alpha = 0.76f))
            .border(0.7.dp, Color(0x4A94A9C4), shape)
            .clickable(onClick = onClick)
            .padding(horizontal = 9.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(3.dp)
    ) {
        if (icon != null) {
            Icon(icon, contentDescription = null, tint = tint, modifier = Modifier.size(13.dp))
        }
        Text(text = label, fontSize = 11.5.sp, fontWeight = FontWeight.Medium, color = tint, maxLines = 1)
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
