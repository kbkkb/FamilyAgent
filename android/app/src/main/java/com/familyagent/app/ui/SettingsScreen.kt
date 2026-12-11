package com.familyagent.app.ui

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Slider
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import com.familyagent.app.BuildConfig
import com.familyagent.app.ui.theme.GlassBadge
import com.familyagent.app.ui.theme.GlassCard
import com.familyagent.app.ui.theme.GlassCircleButton
import com.familyagent.app.ui.theme.LiquidGlassBackdrop
import com.familyagent.app.ui.theme.LiquidPrimaryButton
import com.familyagent.app.ui.theme.LiquidTokens
import com.familyagent.app.ui.theme.LiquidTopBar
import com.familyagent.app.ui.theme.liquidTextFieldColors
import java.io.File

@Composable
fun SettingsScreen(
    vm: ChatViewModel,
    onOpenMembers: () -> Unit = {},
    onOpenUsage: () -> Unit = {},
    onBack: () -> Unit
) {
    val context = LocalContext.current
    val state by vm.state.collectAsState()
    var nickname by remember(state.session.displayName) { mutableStateOf(state.session.displayName) }
    var showLogoutConfirm by remember { mutableStateOf(false) }

    LaunchedEffect(Unit) { vm.refreshAll() }

    LiquidGlassBackdrop {
        Scaffold(
            containerColor = Color.Transparent,
            topBar = {
                LiquidTopBar(
                    title = "个人设置",
                    subtitle = "v${BuildConfig.VERSION_NAME} · ${state.session.displayName}",
                    navigation = {
                        GlassCircleButton(onClick = onBack) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回", modifier = Modifier.size(19.dp))
                        }
                    }
                )
            }
        ) { padding ->
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(padding)
                    .navigationBarsPadding()
                    .padding(horizontal = 14.dp, vertical = 6.dp)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                // 1. Profile & Family Permission Entry
                GlassCard(modifier = Modifier.fillMaxWidth(), highlighted = true, contentPadding = PaddingValues(18.dp)) {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text("个人资料与权限", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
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
                                shape = RoundedCornerShape(15.dp),
                                colors = liquidTextFieldColors(),
                                modifier = Modifier.weight(1f)
                            )
                            LiquidPrimaryButton(
                                onClick = {
                                    if (nickname.isNotBlank()) {
                                        vm.updateNickname(nickname)
                                        Toast.makeText(context, "昵称已更新", Toast.LENGTH_SHORT).show()
                                    }
                                },
                                enabled = nickname.isNotBlank() && nickname.trim() != state.session.displayName,
                                height = 46.dp
                            ) { Text("保存", fontWeight = FontWeight.SemiBold) }
                        }
                        val roleText = when {
                            state.session.isAdmin -> "家庭管理员（可拉人/管权限）"
                            state.session.canInvite -> "家庭成员（可邀请新成员）"
                            !state.session.canEditFamily -> "家庭成员（共享只读）"
                            else -> "家庭成员"
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                            GlassBadge(
                                text = roleText,
                                containerColor = if (state.session.isAdmin) LiquidTokens.SapphireSoft else Color.White.copy(alpha = 0.75f),
                                contentColor = if (state.session.isAdmin) LiquidTokens.SapphireText else LiquidTokens.InkSecondary
                            )
                            Text(
                                text = "ID ${state.session.deviceId.take(10)}…",
                                style = MaterialTheme.typography.labelSmall,
                                color = LiquidTokens.InkMuted
                            )
                        }
                        if (state.session.effectiveCanInvite) {
                            LiquidPrimaryButton(
                                onClick = onOpenMembers,
                                height = 44.dp,
                                modifier = Modifier.fillMaxWidth()
                            ) {
                                Text(
                                    text = if (state.session.isAdmin) "打开「成员权限与邀请拉人」" else "生成一次性邀请码拉人",
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 14.sp
                                )
                            }
                        }
                    }
                }

                // 2. Server, Active Provider & Family Quota
                GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(18.dp)) {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("当前服务与额度", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                        Text("服务器：${state.session.serverUrl}", style = MaterialTheme.typography.bodyMedium, color = LiquidTokens.InkPrimary)
                        Text(
                            "当前 AI：${state.activeProvider} / ${state.activeModel}",
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.SemiBold,
                            color = LiquidTokens.SapphireText
                        )
                        Text(
                            "安全证书 (mTLS)：${if (state.session.hasMtlsCert) "已导入双向证书 ✅" else "未启用（标准模式）"}",
                            style = MaterialTheme.typography.bodySmall,
                            color = LiquidTokens.InkSecondary
                        )
                        Text(
                            "语音朗读引擎：${if (state.cloudTtsEnabled) "云端拟真 TTS ✅（自动回退本机）" else "手机免费自带 TTS（可在管理后台开启云端 TTS）"}",
                            style = MaterialTheme.typography.bodySmall,
                            color = LiquidTokens.InkSecondary
                        )
                        if (state.monthlyHardUSD > 0) {
                            Spacer(Modifier.height(4.dp))
                            val pct = (state.monthlyUsedUSD / state.monthlyHardUSD).toFloat().coerceIn(0f, 1f)
                            Text(
                                text = "本月家庭估算消耗：$${"%.4f".format(state.monthlyUsedUSD)} / 上限 $${"%.2f".format(state.monthlyHardUSD)}",
                                style = MaterialTheme.typography.bodySmall,
                                color = LiquidTokens.InkSecondary
                            )
                            LinearProgressIndicator(
                                progress = { pct },
                                color = LiquidTokens.SapphireEnd,
                                trackColor = LiquidTokens.GlassTrack,
                                modifier = Modifier.fillMaxWidth().height(8.dp).clip(RoundedCornerShape(999.dp))
                            )
                        } else if (state.monthlyUsedUSD > 0) {
                            Text(
                                text = "本月家庭估算消耗：$${"%.4f".format(state.monthlyUsedUSD)}（未设上限）",
                                style = MaterialTheme.typography.bodySmall,
                                color = LiquidTokens.InkSecondary
                            )
                        }
                        Spacer(Modifier.height(4.dp))
                        OutlinedButton(
                            onClick = onOpenUsage,
                            shape = RoundedCornerShape(999.dp),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Text("查看各模型用量与日期明细", fontWeight = FontWeight.SemiBold)
                        }
                    }
                }

                // 3. Reading, Care Mode, TTS & Location Preferences
                GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(18.dp)) {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text("阅读与语音偏好", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text("长辈关怀模式（大字语音首页）", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
                                Text("开启后首页突出超大「点我说话」按钮和快捷大卡片，并自动放大字体", style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkSecondary)
                            }
                            Switch(
                                checked = state.prefs.careMode,
                                onCheckedChange = { enabled ->
                                    val nextScale = if (enabled) maxOf(state.prefs.fontScale, 1.3f) else state.prefs.fontScale
                                    vm.updatePrefs(state.prefs.copy(careMode = enabled, fontScale = nextScale))
                                }
                            )
                        }

                        HorizontalDivider(color = LiquidTokens.Hairline)
                        Text("聊天字体大小", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            listOf(1.0f to "标准", 1.15f to "偏大", 1.3f to "超大").forEach { (scale, label) ->
                                FilterChip(
                                    selected = state.prefs.fontScale == scale,
                                    onClick = { vm.updatePrefs(state.prefs.copy(fontScale = scale)) },
                                    shape = RoundedCornerShape(999.dp),
                                    label = { Text(label) }
                                )
                            }
                        }

                        HorizontalDivider(color = LiquidTokens.Hairline)
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text("AI 回复自动语音朗读", style = MaterialTheme.typography.bodyMedium)
                                Text("开启后普通文字聊天也会自动念出回复", style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkSecondary)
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

                        HorizontalDivider(color = LiquidTokens.Hairline)
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text("位置感知辅助", style = MaterialTheme.typography.bodyMedium)
                                Text("向 AI 提供粗略城市位置以便自动查询当地天气与交通", style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkSecondary)
                            }
                            Switch(
                                checked = state.regionMode != "OFF",
                                onCheckedChange = { enabled -> vm.setLocationEnabled(enabled) }
                            )
                        }
                    }
                }

                // 4. Mode B Voice Call Tuning
                GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(18.dp)) {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text("免提语音通话设置", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)

                        Text("说完停顿多久自动发送", style = MaterialTheme.typography.bodyMedium)
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            listOf(1000L to "1.0 秒(快)", 1400L to "1.4 秒(推荐)", 2000L to "2.0 秒(从容)").forEach { (ms, label) ->
                                FilterChip(
                                    selected = state.prefs.vadPauseMs == ms,
                                    onClick = { vm.updatePrefs(state.prefs.copy(vadPauseMs = ms)) },
                                    shape = RoundedCornerShape(999.dp),
                                    label = { Text(label) }
                                )
                            }
                        }

                        Text("麦克风收音灵敏度", style = MaterialTheme.typography.bodyMedium)
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            listOf(650.0 to "高(室内)", 950.0 to "中(默认)", 1400.0 to "低(户外)").forEach { (th, label) ->
                                FilterChip(
                                    selected = state.prefs.vadThreshold == th,
                                    onClick = { vm.updatePrefs(state.prefs.copy(vadThreshold = th)) },
                                    shape = RoundedCornerShape(999.dp),
                                    label = { Text(label) }
                                )
                            }
                        }
                    }
                }

                // 5. GitHub OTA Incremental Update
                GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(18.dp)) {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("版本与 GitHub 在线更新", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                        Text(
                            "当前 App：v${BuildConfig.VERSION_NAME} (Build ${BuildConfig.VERSION_CODE})  ·  服务端：${state.serverVersion.ifBlank { "—" }}",
                            style = MaterialTheme.typography.bodySmall,
                            color = LiquidTokens.InkSecondary
                        )
                        val upd = state.updateInfo
                        if (upd != null && upd.hasUpdate) {
                            Text(
                                "发现新版本：${upd.latestVersion}" + if (upd.apkSize > 0) " (${"%.2f".format(upd.apkSize / 1048576.0)} MB)" else "",
                                style = MaterialTheme.typography.bodyMedium,
                                fontWeight = FontWeight.SemiBold,
                                color = LiquidTokens.SapphireText
                            )
                            if (upd.releaseNotes.isNotBlank()) {
                                Text(
                                    text = upd.releaseNotes.take(260),
                                    style = MaterialTheme.typography.bodySmall,
                                    color = LiquidTokens.InkSecondary
                                )
                            }
                        } else if (upd != null && upd.error.isBlank() && upd.latestVersion.isNotBlank()) {
                            GlassBadge(
                                text = "已是最新版本（${upd.latestVersion}）",
                                containerColor = LiquidTokens.EmeraldSoft,
                                contentColor = LiquidTokens.EmeraldLive
                            )
                        }
                        if (state.isDownloadingUpdate || state.updateDownloadLabel.isNotBlank()) {
                            Text(state.updateDownloadLabel, style = MaterialTheme.typography.bodySmall)
                            LinearProgressIndicator(
                                progress = { (state.updateDownloadPercent / 100f).coerceIn(0f, 1f) },
                                modifier = Modifier.fillMaxWidth().height(8.dp).clip(RoundedCornerShape(999.dp))
                            )
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            OutlinedButton(
                                onClick = { vm.checkForUpdates(force = true, silent = false) },
                                enabled = !state.isCheckingUpdate && !state.isDownloadingUpdate,
                                shape = RoundedCornerShape(999.dp),
                                modifier = Modifier.weight(1f)
                            ) { Text(if (state.isCheckingUpdate) "检查中…" else "检查更新") }

                            if (upd != null && upd.hasUpdate) {
                                LiquidPrimaryButton(
                                    onClick = {
                                        vm.downloadUpdateApk { apk -> installUpdateApk(context, apk) }
                                    },
                                    enabled = !state.isDownloadingUpdate,
                                    height = 40.dp,
                                    modifier = Modifier.weight(1f)
                                ) { Text(if (state.isDownloadingUpdate) "下载中…" else "下载并更新", fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold) }
                            }
                        }
                    }
                }

                // 6. Cache & Unbind
                GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(18.dp)) {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text("缓存与账号", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                        OutlinedButton(
                            onClick = {
                                val freedKb = vm.clearLocalMediaCache()
                                Toast.makeText(context, "已清理临时缓存 ${freedKb} KB", Toast.LENGTH_SHORT).show()
                            },
                            shape = RoundedCornerShape(999.dp),
                            modifier = Modifier.fillMaxWidth()
                        ) { Text("清理本地临时媒体缓存") }

                        Button(
                            onClick = { showLogoutConfirm = true },
                            shape = RoundedCornerShape(999.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = LiquidTokens.CoralEnd, contentColor = Color.White),
                            modifier = Modifier.fillMaxWidth()
                        ) { Text("解绑并退出当前家庭服务器", fontWeight = FontWeight.SemiBold) }
                    }
                }
                Spacer(Modifier.height(14.dp))
            }
        }

        if (showLogoutConfirm) {
            AlertDialog(
                onDismissRequest = { showLogoutConfirm = false },
                containerColor = Color(0xF5F7FAFE),
                shape = RoundedCornerShape(26.dp),
                title = { Text("确认解绑并退出？", fontWeight = FontWeight.Bold) },
                text = {
                    Text(
                        "退出后当前设备将与家庭服务器断开连接，重新登录需使用换机重登码或新邀请码。\n\n" +
                            "上次服务器地址、长辈关怀模式与语音偏好会自动保留，云端历史对话记录不会丢失。"
                    )
                },
                confirmButton = {
                    Button(
                        onClick = {
                            showLogoutConfirm = false
                            vm.logout()
                        },
                        shape = RoundedCornerShape(999.dp),
                        colors = ButtonDefaults.buttonColors(containerColor = LiquidTokens.CoralEnd, contentColor = Color.White)
                    ) { Text("确认解绑") }
                },
                dismissButton = {
                    TextButton(onClick = { showLogoutConfirm = false }) { Text("取消") }
                }
            )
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
