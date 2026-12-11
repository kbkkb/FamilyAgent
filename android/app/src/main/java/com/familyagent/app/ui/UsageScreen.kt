package com.familyagent.app.ui

import android.app.DatePickerDialog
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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.familyagent.app.data.UsageLogEntryItem
import com.familyagent.app.data.UsageReportResponse
import com.familyagent.app.ui.theme.GlassBadge
import com.familyagent.app.ui.theme.GlassCard
import com.familyagent.app.ui.theme.GlassCircleButton
import com.familyagent.app.ui.theme.LiquidGlassBackdrop
import com.familyagent.app.ui.theme.LiquidSegmentedBar
import com.familyagent.app.ui.theme.LiquidTokens
import com.familyagent.app.ui.theme.LiquidTopBar
import kotlinx.coroutines.launch
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import java.util.TimeZone

@Composable
fun UsageScreen(
    vm: ChatViewModel,
    onBack: () -> Unit
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var rangeKey by remember { mutableStateOf("month") }
    var fromDate by remember { mutableStateOf(LocalDate.now().withDayOfMonth(1).toString()) }
    var toDate by remember { mutableStateOf(LocalDate.now().toString()) }
    var selectedUserId by remember { mutableStateOf("") }
    var selectedModel by remember { mutableStateOf("") }
    var selectedKind by remember { mutableStateOf("") }
    var activeTab by remember { mutableIntStateOf(0) } // 0=按模型, 1=按日/成员, 2=精确流水

    var report by remember { mutableStateOf<UsageReportResponse?>(null) }
    var logs by remember { mutableStateOf<List<UsageLogEntryItem>>(emptyList()) }
    var isBusy by remember { mutableStateOf(false) }
    var isLoadingMore by remember { mutableStateOf(false) }
    var errorMsg by remember { mutableStateOf<String?>(null) }

    val tzOffsetMin = remember { TimeZone.getDefault().getOffset(System.currentTimeMillis()) / 60000 }

    fun loadReport(appendOffset: Int = 0) {
        scope.launch {
            if (appendOffset == 0) isBusy = true else isLoadingMore = true
            errorMsg = null
            vm.fetchUsageReport(
                fromDate = fromDate,
                toDate = toDate,
                userId = selectedUserId,
                model = selectedModel,
                kind = selectedKind,
                tzOffsetMin = tzOffsetMin,
                limit = 40,
                offset = appendOffset
            ).onSuccess { res ->
                report = res
                logs = if (appendOffset == 0) res.items else (logs + res.items).distinctBy { it.id }
            }.onFailure { e ->
                errorMsg = e.message ?: "加载用量明细失败"
            }
            isBusy = false
            isLoadingMore = false
        }
    }

    fun applyPreset(key: String) {
        rangeKey = key
        val today = LocalDate.now()
        when (key) {
            "today" -> {
                fromDate = today.toString()
                toDate = today.toString()
            }
            "yesterday" -> {
                val y = today.minusDays(1)
                fromDate = y.toString()
                toDate = y.toString()
            }
            "7d" -> {
                fromDate = today.minusDays(6).toString()
                toDate = today.toString()
            }
            "month" -> {
                fromDate = today.withDayOfMonth(1).toString()
                toDate = today.toString()
            }
            "30d" -> {
                fromDate = today.minusDays(29).toString()
                toDate = today.toString()
            }
            "all" -> {
                fromDate = ""
                toDate = ""
            }
        }
    }

    fun pickDate(current: String, onPicked: (String) -> Unit) {
        val base = runCatching { LocalDate.parse(current) }.getOrElse { LocalDate.now() }
        DatePickerDialog(
            context,
            { _, year, month, day ->
                val picked = LocalDate.of(year, month + 1, day).toString()
                rangeKey = "custom"
                onPicked(picked)
            },
            base.year,
            base.monthValue - 1,
            base.dayOfMonth
        ).show()
    }

    LaunchedEffect(fromDate, toDate, selectedUserId, selectedModel, selectedKind) {
        loadReport(0)
    }

    LiquidGlassBackdrop {
        Scaffold(
            containerColor = Color.Transparent,
            topBar = {
                LiquidTopBar(
                    title = "模型用量明细",
                    subtitle = if (report?.canViewAll == true) "全家庭 / 按成员与模型精确统计" else "我的各模型与日期消耗明细",
                    navigation = {
                        GlassCircleButton(onClick = onBack) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回", modifier = Modifier.size(19.dp))
                        }
                    },
                    actions = {
                        GlassCircleButton(onClick = { loadReport(0) }) {
                            Icon(Icons.Default.Refresh, contentDescription = "刷新", modifier = Modifier.size(19.dp))
                        }
                    }
                )
            }
        ) { padding ->
            LazyColumn(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(padding)
                    .navigationBarsPadding(),
                contentPadding = PaddingValues(horizontal = 14.dp, vertical = 8.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                if (isBusy) {
                    item {
                        LinearProgressIndicator(
                            color = LiquidTokens.SapphireEnd,
                            trackColor = Color.Transparent,
                            modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(999.dp))
                        )
                    }
                }

                // 1. Filters Card (Date presets + custom date picker + Member + Type + Model)
                item {
                    GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(14.dp)) {
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                val presets = listOf(
                                    "today" to "今日",
                                    "yesterday" to "昨日",
                                    "7d" to "近7天",
                                    "month" to "本月",
                                    "30d" to "近30天",
                                    "all" to "全部"
                                )
                                items(presets) { (k, label) ->
                                    FilterChip(
                                        selected = rangeKey == k,
                                        onClick = { applyPreset(k) },
                                        shape = RoundedCornerShape(999.dp),
                                        label = { Text(label, fontSize = 12.5.sp) }
                                    )
                                }
                            }

                            // Custom date picker pills
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                OutlinedButton(
                                    onClick = { pickDate(fromDate) { fromDate = it } },
                                    shape = RoundedCornerShape(999.dp),
                                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                                    modifier = Modifier.weight(1f)
                                ) {
                                    Icon(Icons.Default.CalendarMonth, contentDescription = null, modifier = Modifier.size(15.dp))
                                    Text(
                                        text = " 起 ${fromDate.ifBlank { "不限" }}",
                                        fontSize = 12.sp,
                                        maxLines = 1
                                    )
                                }
                                OutlinedButton(
                                    onClick = { pickDate(toDate) { toDate = it } },
                                    shape = RoundedCornerShape(999.dp),
                                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                                    modifier = Modifier.weight(1f)
                                ) {
                                    Icon(Icons.Default.CalendarMonth, contentDescription = null, modifier = Modifier.size(15.dp))
                                    Text(
                                        text = " 止 ${toDate.ifBlank { "不限" }}",
                                        fontSize = 12.sp,
                                        maxLines = 1
                                    )
                                }
                            }

                            // Admin member selector
                            val members = report?.members.orEmpty()
                            if (report?.canViewAll == true && members.isNotEmpty()) {
                                LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    item {
                                        FilterChip(
                                            selected = selectedUserId.isBlank(),
                                            onClick = { selectedUserId = "" },
                                            shape = RoundedCornerShape(999.dp),
                                            label = { Text("全部成员", fontSize = 12.sp) }
                                        )
                                    }
                                    items(members, key = { it.id }) { m ->
                                        FilterChip(
                                            selected = selectedUserId == m.id,
                                            onClick = { selectedUserId = if (selectedUserId == m.id) "" else m.id },
                                            shape = RoundedCornerShape(999.dp),
                                            label = { Text(m.displayName, fontSize = 12.sp) }
                                        )
                                    }
                                }
                            }

                            // Type filter
                            LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                val kinds = listOf(
                                    "" to "全部类型",
                                    "chat" to "对话",
                                    "image" to "图像",
                                    "tts" to "语音",
                                    "profile" to "画像"
                                )
                                items(kinds) { (k, label) ->
                                    FilterChip(
                                        selected = selectedKind == k,
                                        onClick = { selectedKind = k },
                                        shape = RoundedCornerShape(999.dp),
                                        label = { Text(label, fontSize = 12.sp) }
                                    )
                                }
                            }

                            // Model filter
                            val models = report?.availableModels.orEmpty()
                            if (models.isNotEmpty()) {
                                LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    item {
                                        FilterChip(
                                            selected = selectedModel.isBlank(),
                                            onClick = { selectedModel = "" },
                                            shape = RoundedCornerShape(999.dp),
                                            label = { Text("全部模型", fontSize = 12.sp) }
                                        )
                                    }
                                    items(models) { m ->
                                        FilterChip(
                                            selected = selectedModel == m,
                                            onClick = { selectedModel = if (selectedModel == m) "" else m },
                                            shape = RoundedCornerShape(999.dp),
                                            label = { Text(m, fontSize = 11.5.sp, fontFamily = FontFamily.Monospace) }
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                if (!errorMsg.isNullOrBlank()) {
                    item {
                        GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(14.dp)) {
                            Text(errorMsg.orEmpty(), color = LiquidTokens.CoralEnd, style = MaterialTheme.typography.bodySmall)
                        }
                    }
                }

                // 2. KPI Summary Card
                report?.let { res ->
                    val t = res.totals
                    item {
                        GlassCard(modifier = Modifier.fillMaxWidth(), highlighted = true, contentPadding = PaddingValues(18.dp)) {
                            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.Bottom
                                ) {
                                    Column {
                                        Text("筛选期估算费用", style = MaterialTheme.typography.labelMedium, color = LiquidTokens.InkSecondary)
                                        Text(
                                            text = "$${"%.4f".format(Locale.US, t.estimatedUsd)}",
                                            fontSize = 28.sp,
                                            fontWeight = FontWeight.ExtraBold,
                                            color = LiquidTokens.SapphireText
                                        )
                                    }
                                    GlassBadge(
                                        text = "${t.requests} 次调用 · ${res.byModel.size} 个模型",
                                        containerColor = LiquidTokens.SapphireSoft,
                                        contentColor = LiquidTokens.SapphireText
                                    )
                                }
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween
                                ) {
                                    MetricMini("输入 Tokens", fmtCompactNum(t.promptTokens))
                                    MetricMini("输出 Tokens", fmtCompactNum(t.outputTokens))
                                    MetricMini("生图次数", "${t.imageRequests} 张")
                                    MetricMini("云端语音", "${fmtCompactNum(t.ttsChars)} 字")
                                }
                            }
                        }
                    }

                    // 3. View Switcher
                    item {
                        LiquidSegmentedBar(
                            options = listOf(
                                "各模型 (${res.byModel.size})",
                                "日期/成员",
                                "明细流水 (${res.totalCount})"
                            ),
                            selectedIndex = activeTab,
                            onSelect = { activeTab = it }
                        )
                    }

                    when (activeTab) {
                        0 -> {
                            if (res.byModel.isEmpty()) {
                                item { EmptyUsageNotice("当前筛选范围内暂无模型消耗记录") }
                            } else {
                                val totalUsd = t.estimatedUsd
                                val totalReq = t.requests
                                items(res.byModel) { bm ->
                                    val share = when {
                                        totalUsd > 0.0 -> (bm.estimatedUsd / totalUsd).toFloat().coerceIn(0f, 1f)
                                        totalReq > 0 -> (bm.requests.toFloat() / totalReq.toFloat()).coerceIn(0f, 1f)
                                        else -> 0f
                                    }
                                    GlassCard(
                                        onClick = {
                                            selectedModel = if (selectedModel == bm.model) "" else bm.model
                                            activeTab = 2
                                        },
                                        modifier = Modifier.fillMaxWidth(),
                                        contentPadding = PaddingValues(15.dp)
                                    ) {
                                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                            Row(
                                                modifier = Modifier.fillMaxWidth(),
                                                horizontalArrangement = Arrangement.SpaceBetween,
                                                verticalAlignment = Alignment.CenterVertically
                                            ) {
                                                Column(modifier = Modifier.weight(1f)) {
                                                    Text(
                                                        text = bm.model,
                                                        fontFamily = FontFamily.Monospace,
                                                        fontWeight = FontWeight.Bold,
                                                        fontSize = 13.5.sp,
                                                        color = LiquidTokens.InkPrimary,
                                                        maxLines = 1,
                                                        overflow = TextOverflow.Ellipsis
                                                    )
                                                    if (bm.providerName.isNotBlank()) {
                                                        Text(
                                                            text = bm.providerName,
                                                            style = MaterialTheme.typography.labelSmall,
                                                            color = LiquidTokens.InkMuted
                                                        )
                                                    }
                                                }
                                                KindGlassBadge(bm.kind)
                                            }
                                            Row(
                                                modifier = Modifier.fillMaxWidth(),
                                                horizontalArrangement = Arrangement.SpaceBetween,
                                                verticalAlignment = Alignment.CenterVertically
                                            ) {
                                                val detail = when (bm.kind) {
                                                    "tts" -> "${bm.requests} 次 · ${fmtCompactNum(bm.promptTokens)} 字符"
                                                    "image" -> "${bm.requests} 张图像"
                                                    else -> "${bm.requests} 次 · 入 ${fmtCompactNum(bm.promptTokens)} / 出 ${fmtCompactNum(bm.outputTokens)}"
                                                }
                                                Text(detail, style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkSecondary)
                                                Text(
                                                    text = "$${"%.4f".format(Locale.US, bm.estimatedUsd)} (${(share * 100).toInt()}%)",
                                                    fontWeight = FontWeight.Bold,
                                                    fontSize = 13.sp,
                                                    color = LiquidTokens.SapphireText
                                                )
                                            }
                                            LinearProgressIndicator(
                                                progress = { share },
                                                color = LiquidTokens.SapphireEnd,
                                                trackColor = LiquidTokens.GlassTrack,
                                                modifier = Modifier.fillMaxWidth().height(5.dp).clip(RoundedCornerShape(999.dp))
                                            )
                                        }
                                    }
                                }
                            }
                        }

                        1 -> {
                            if (res.canViewAll && res.byUser.isNotEmpty()) {
                                item {
                                    Text(
                                        "按使用者统计（点击可筛选该成员）",
                                        style = MaterialTheme.typography.labelLarge,
                                        fontWeight = FontWeight.Bold,
                                        color = LiquidTokens.InkSecondary,
                                        modifier = Modifier.padding(horizontal = 4.dp)
                                    )
                                }
                                items(res.byUser, key = { it.userId }) { u ->
                                    GlassCard(
                                        onClick = {
                                            selectedUserId = if (selectedUserId == u.userId) "" else u.userId
                                        },
                                        modifier = Modifier.fillMaxWidth(),
                                        contentPadding = PaddingValues(14.dp)
                                    ) {
                                        Row(
                                            modifier = Modifier.fillMaxWidth(),
                                            horizontalArrangement = Arrangement.SpaceBetween,
                                            verticalAlignment = Alignment.CenterVertically
                                        ) {
                                            Column(modifier = Modifier.weight(1f)) {
                                                Text(u.displayName, fontWeight = FontWeight.Bold, fontSize = 14.5.sp)
                                                Text(
                                                    "${u.requests} 次 · 入 ${fmtCompactNum(u.promptTokens)} / 出 ${fmtCompactNum(u.outputTokens)}",
                                                    style = MaterialTheme.typography.bodySmall,
                                                    color = LiquidTokens.InkSecondary
                                                )
                                            }
                                            Text(
                                                "$${"%.4f".format(Locale.US, u.estimatedUsd)}",
                                                fontWeight = FontWeight.Bold,
                                                color = LiquidTokens.SapphireText
                                            )
                                        }
                                    }
                                }
                            }

                            item {
                                Text(
                                    "按日期统计",
                                    style = MaterialTheme.typography.labelLarge,
                                    fontWeight = FontWeight.Bold,
                                    color = LiquidTokens.InkSecondary,
                                    modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp)
                                )
                            }
                            val daysDesc = res.byDay.asReversed()
                            if (daysDesc.isEmpty()) {
                                item { EmptyUsageNotice("当前筛选范围内暂无按日数据") }
                            } else {
                                items(daysDesc, key = { it.day }) { d ->
                                    GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(14.dp)) {
                                        Row(
                                            modifier = Modifier.fillMaxWidth(),
                                            horizontalArrangement = Arrangement.SpaceBetween,
                                            verticalAlignment = Alignment.CenterVertically
                                        ) {
                                            Column {
                                                Text(d.day, fontFamily = FontFamily.Monospace, fontWeight = FontWeight.Bold, fontSize = 14.sp)
                                                Text(
                                                    "${d.requests} 次 · 入 ${fmtCompactNum(d.promptTokens)} / 出 ${fmtCompactNum(d.outputTokens)}",
                                                    style = MaterialTheme.typography.bodySmall,
                                                    color = LiquidTokens.InkSecondary
                                                )
                                            }
                                            Text(
                                                "$${"%.4f".format(Locale.US, d.estimatedUsd)}",
                                                fontWeight = FontWeight.Bold,
                                                color = LiquidTokens.SapphireText
                                            )
                                        }
                                    }
                                }
                            }
                        }

                        else -> {
                            if (logs.isEmpty()) {
                                item { EmptyUsageNotice("当前筛选条件下暂无调用流水记录") }
                            } else {
                                items(logs, key = { it.id }) { entry ->
                                    GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(14.dp)) {
                                        Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
                                            Row(
                                                modifier = Modifier.fillMaxWidth(),
                                                horizontalArrangement = Arrangement.SpaceBetween,
                                                verticalAlignment = Alignment.CenterVertically
                                            ) {
                                                Text(
                                                    text = formatLocalDateTime(entry.createdAt),
                                                    fontFamily = FontFamily.Monospace,
                                                    fontSize = 12.sp,
                                                    color = LiquidTokens.InkSecondary
                                                )
                                                Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                                    GlassBadge(
                                                        text = entry.userDisplayName,
                                                        containerColor = Color.White.copy(alpha = 0.78f),
                                                        contentColor = LiquidTokens.InkPrimary
                                                    )
                                                    KindGlassBadge(entry.kind)
                                                }
                                            }
                                            Text(
                                                text = buildString {
                                                    append(entry.model)
                                                    if (entry.providerName.isNotBlank()) append(" · ").append(entry.providerName)
                                                },
                                                fontFamily = FontFamily.Monospace,
                                                fontWeight = FontWeight.SemiBold,
                                                fontSize = 13.sp,
                                                color = LiquidTokens.InkPrimary,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                            Row(
                                                modifier = Modifier.fillMaxWidth(),
                                                horizontalArrangement = Arrangement.SpaceBetween,
                                                verticalAlignment = Alignment.CenterVertically
                                            ) {
                                                val ioText = when (entry.kind) {
                                                    "tts" -> "${entry.promptTokens} 字符"
                                                    "image" -> "1 张生成图"
                                                    else -> "入 ${entry.promptTokens} / 出 ${entry.outputTokens} tok"
                                                }
                                                Text(ioText, style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkSecondary)
                                                Text(
                                                    text = "$${"%.5f".format(Locale.US, entry.estimatedUsd)}",
                                                    fontWeight = FontWeight.Bold,
                                                    fontSize = 13.sp,
                                                    color = LiquidTokens.SapphireText
                                                )
                                            }
                                            if (entry.conversationTitle.isNotBlank()) {
                                                Text(
                                                    text = "会话：${entry.conversationTitle}",
                                                    style = MaterialTheme.typography.labelSmall,
                                                    color = LiquidTokens.InkMuted,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis
                                                )
                                            }
                                        }
                                    }
                                }
                                if (logs.size < res.totalCount) {
                                    item {
                                        OutlinedButton(
                                            onClick = { loadReport(logs.size) },
                                            enabled = !isLoadingMore,
                                            shape = RoundedCornerShape(999.dp),
                                            modifier = Modifier.fillMaxWidth()
                                        ) {
                                            Text(if (isLoadingMore) "加载中…" else "加载更多（已显示 ${logs.size} / ${res.totalCount}）")
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                item { Spacer(Modifier.height(14.dp)) }
            }
        }
    }
}

@Composable
private fun MetricMini(label: String, value: String) {
    Column {
        Text(label, style = MaterialTheme.typography.labelSmall, color = LiquidTokens.InkMuted)
        Text(value, fontWeight = FontWeight.Bold, fontSize = 13.sp, color = LiquidTokens.InkPrimary)
    }
}

@Composable
private fun KindGlassBadge(kind: String) {
    val (label, bg, fg) = when (kind) {
        "image" -> Triple("图像", Color(0x24F59E0B), Color(0xFFB45309))
        "tts" -> Triple("语音", LiquidTokens.EmeraldSoft, LiquidTokens.EmeraldLive)
        "profile" -> Triple("画像", Color.White.copy(alpha = 0.78f), LiquidTokens.InkSecondary)
        else -> Triple("对话", LiquidTokens.SapphireSoft, LiquidTokens.SapphireText)
    }
    GlassBadge(text = label, containerColor = bg, contentColor = fg)
}

@Composable
private fun EmptyUsageNotice(message: String) {
    GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(22.dp)) {
        Text(message, style = MaterialTheme.typography.bodyMedium, color = LiquidTokens.InkMuted)
    }
}

private fun fmtCompactNum(n: Long): String {
    return when {
        n >= 1_000_000L -> "${"%.2f".format(Locale.US, n / 1_000_000.0)}M"
        n >= 10_000L -> "${"%.1f".format(Locale.US, n / 1_000.0)}k"
        else -> String.format(Locale.US, "%,d", n)
    }
}

private fun formatLocalDateTime(iso: String): String {
    if (iso.isBlank()) return "—"
    return runCatching {
        val dt = Instant.parse(iso).atZone(ZoneId.systemDefault())
        DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss", Locale.US).format(dt)
    }.getOrElse { iso.take(19).replace('T', ' ') }
}
