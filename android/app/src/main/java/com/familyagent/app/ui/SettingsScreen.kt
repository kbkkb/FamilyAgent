package com.familyagent.app.ui

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import android.widget.Toast
import androidx.core.content.FileProvider
import com.familyagent.app.BuildConfig
import java.io.File
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Slider
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(
    vm: ChatViewModel,
    onBack: () -> Unit
) {
    val context = LocalContext.current
    val state by vm.state.collectAsState()
    var nickname by remember(state.session.displayName) { mutableStateOf(state.session.displayName) }

    LaunchedEffect(Unit) { vm.refreshAll() }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text("个人设置") },
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                }
            )
        }
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .padding(16.dp)
                .verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            // 1. Profile
            Card(modifier = Modifier.fillMaxWidth()) {
                Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text("个人资料", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        OutlinedTextField(
                            value = nickname,
                            onValueChange = { nickname = it },
                            label = { Text("我的称呼") },
                            singleLine = true,
                            modifier = Modifier.weight(1f)
                        )
                        Button(
                            onClick = {
                                if (nickname.isNotBlank()) {
                                    vm.updateNickname(nickname)
                                    Toast.makeText(context, "昵称已更新", Toast.LENGTH_SHORT).show()
                                }
                            },
                            enabled = nickname.isNotBlank() && nickname.trim() != state.session.displayName
                        ) { Text("保存") }
                    }
                    Text(
                        text = "角色：${if (state.session.role == "admin") "家庭管理员" else "家庭成员"}  ·  设备 ID：${state.session.deviceId.take(14)}…",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            }

            // 2. Server, Active Provider & Family Quota
            Card(modifier = Modifier.fillMaxWidth()) {
                Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("当前服务与额度", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                    Text("服务器：${state.session.serverUrl}", style = MaterialTheme.typography.bodyMedium)
                    Text(
                        "当前 AI：${state.activeProvider} / ${state.activeModel}",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.primary
                    )
                    Text(
                        "安全证书 (mTLS)：${if (state.session.hasMtlsCert) "已导入双向证书 ✅" else "未启用（标准模式）"}",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    if (state.monthlyHardUSD > 0) {
                        Spacer(Modifier.height(4.dp))
                        val pct = (state.monthlyUsedUSD / state.monthlyHardUSD).toFloat().coerceIn(0f, 1f)
                        Text(
                            text = "本月家庭估算消耗：$${"%.4f".format(state.monthlyUsedUSD)} / 上限 $${"%.2f".format(state.monthlyHardUSD)}",
                            style = MaterialTheme.typography.bodySmall
                        )
                        LinearProgressIndicator(progress = { pct }, modifier = Modifier.fillMaxWidth())
                    }
                }
            }

            // 3. Reading, TTS & Location Preferences
            Card(modifier = Modifier.fillMaxWidth()) {
                Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text("阅读与语音偏好", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)

                    Text("聊天字体大小", style = MaterialTheme.typography.bodyMedium)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        listOf(1.0f to "标准", 1.15f to "偏大", 1.3f to "超大").forEach { (scale, label) ->
                            FilterChip(
                                selected = state.prefs.fontScale == scale,
                                onClick = { vm.updatePrefs(state.prefs.copy(fontScale = scale)) },
                                label = { Text(label) }
                            )
                        }
                    }

                    HorizontalDivider()
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("AI 回复自动语音朗读", style = MaterialTheme.typography.bodyMedium)
                            Text("开启后普通文字聊天也会自动念出回复", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Switch(
                            checked = state.prefs.autoReadReply,
                            onCheckedChange = { vm.updatePrefs(state.prefs.copy(autoReadReply = it)) }
                        )
                    }

                    Column {
                        Text("语音播报语速：${"%.1f".format(state.prefs.ttsSpeechRate)}x", style = MaterialTheme.typography.bodyMedium)
                        Slider(
                            value = state.prefs.ttsSpeechRate,
                            onValueChange = { vm.updatePrefs(state.prefs.copy(ttsSpeechRate = it)) },
                            valueRange = 0.7f..1.5f,
                            steps = 7
                        )
                    }

                    HorizontalDivider()
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("位置感知辅助", style = MaterialTheme.typography.bodyMedium)
                            Text("向 AI 提供粗略城市位置以便自动查询当地天气与交通", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Switch(
                            checked = state.regionMode != "OFF",
                            onCheckedChange = { enabled -> vm.setLocationEnabled(enabled) }
                        )
                    }
                }
            }

            // 4. Mode B Voice Call Tuning
            Card(modifier = Modifier.fillMaxWidth()) {
                Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text("免提语音通话设置 (模式 B)", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)

                    Text("说完停顿多久自动发送", style = MaterialTheme.typography.bodyMedium)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        listOf(1000L to "1.0 秒(快)", 1400L to "1.4 秒(推荐)", 2000L to "2.0 秒(从容)").forEach { (ms, label) ->
                            FilterChip(
                                selected = state.prefs.vadPauseMs == ms,
                                onClick = { vm.updatePrefs(state.prefs.copy(vadPauseMs = ms)) },
                                label = { Text(label) }
                            )
                        }
                    }

                    Text("麦克风收音灵敏度", style = MaterialTheme.typography.bodyMedium)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        listOf(650.0 to "高(安静室内)", 950.0 to "中(默认)", 1400.0 to "低(嘈杂户外)").forEach { (th, label) ->
                            FilterChip(
                                selected = state.prefs.vadThreshold == th,
                                onClick = { vm.updatePrefs(state.prefs.copy(vadThreshold = th)) },
                                label = { Text(label) }
                            )
                        }
                    }
                }
            }

            // 5. GitHub OTA Incremental Update
            Card(modifier = Modifier.fillMaxWidth()) {
                Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("版本与 GitHub 在线更新", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                    Text(
                        "当前 App：v${BuildConfig.VERSION_NAME} (Build ${BuildConfig.VERSION_CODE})  ·  服务端：${state.serverVersion.ifBlank { "—" }}",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    val upd = state.updateInfo
                    if (upd != null && upd.hasUpdate) {
                        Text(
                            "发现新版本：${upd.latestVersion}" + if (upd.apkSize > 0) " (${"%.2f".format(upd.apkSize / 1048576.0)} MB)" else "",
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.primary
                        )
                        if (upd.releaseNotes.isNotBlank()) {
                            Text(
                                text = upd.releaseNotes.take(260),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    } else if (upd != null && upd.error.isBlank() && upd.latestVersion.isNotBlank()) {
                        Text(
                            "已是最新版本（最新发版 ${upd.latestVersion}）",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.primary
                        )
                    }
                    if (state.isDownloadingUpdate || state.updateDownloadLabel.isNotBlank()) {
                        Text(state.updateDownloadLabel, style = MaterialTheme.typography.bodySmall)
                        LinearProgressIndicator(
                            progress = { (state.updateDownloadPercent / 100f).coerceIn(0f, 1f) },
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedButton(
                            onClick = { vm.checkForUpdates(force = true, silent = false) },
                            enabled = !state.isCheckingUpdate && !state.isDownloadingUpdate,
                            modifier = Modifier.weight(1f)
                        ) { Text(if (state.isCheckingUpdate) "检查中…" else "检查更新") }

                        if (upd != null && upd.hasUpdate) {
                            Button(
                                onClick = {
                                    vm.downloadUpdateApk { apk -> installUpdateApk(context, apk) }
                                },
                                enabled = !state.isDownloadingUpdate,
                                modifier = Modifier.weight(1f)
                            ) { Text(if (state.isDownloadingUpdate) "下载中…" else "下载并更新") }
                        }
                    }
                }
            }

            // 6. Cache & Unbind
            Card(modifier = Modifier.fillMaxWidth()) {
                Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text("缓存与账号", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                    OutlinedButton(
                        onClick = {
                            val freedKb = vm.clearLocalMediaCache()
                            Toast.makeText(context, "已清理临时缓存 ${freedKb} KB", Toast.LENGTH_SHORT).show()
                        },
                        modifier = Modifier.fillMaxWidth()
                    ) { Text("清理本地临时媒体缓存") }

                    Button(
                        onClick = { vm.logout() },
                        colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error),
                        modifier = Modifier.fillMaxWidth()
                    ) { Text("解绑并退出当前家庭服务器") }
                }
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}

internal fun installUpdateApk(context: Context, apkFile: File) {
    if (!context.packageManager.canRequestPackageInstalls()) {
        Toast.makeText(context, "请先开启「允许安装此来源应用」，返回后再点下载更新即可直接安装", Toast.LENGTH_LONG).show()
        val settingsIntent = Intent(
            Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
            Uri.parse("package:${context.packageName}")
        ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        context.startActivity(settingsIntent)
        return
    }
    val apkUri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", apkFile)
    val intent = Intent(Intent.ACTION_VIEW).apply {
        setDataAndType(apkUri, "application/vnd.android.package-archive")
        addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    }
    context.startActivity(intent)
}
