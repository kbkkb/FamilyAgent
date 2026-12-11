package com.familyagent.app.ui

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
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.familyagent.app.data.SharedMemoryItem
import com.familyagent.app.data.SharedTripItem
import com.familyagent.app.ui.theme.GlassBadge
import com.familyagent.app.ui.theme.GlassCard
import com.familyagent.app.ui.theme.GlassCircleButton
import com.familyagent.app.ui.theme.LiquidGlassBackdrop
import com.familyagent.app.ui.theme.LiquidSegmentedBar
import com.familyagent.app.ui.theme.LiquidTokens
import com.familyagent.app.ui.theme.LiquidTopBar
import com.familyagent.app.ui.theme.liquidSapphireBrush
import com.familyagent.app.ui.theme.liquidTextFieldColors
import java.time.LocalDate

@Composable
fun FamilyScreen(
    vm: ChatViewModel,
    onBack: () -> Unit
) {
    val state by vm.state.collectAsState()
    var tabIndex by remember { mutableIntStateOf(0) }
    var showAddDialog by remember { mutableStateOf(false) }
    var pendingDeleteMemory by remember { mutableStateOf<SharedMemoryItem?>(null) }
    var pendingDeleteTrip by remember { mutableStateOf<SharedTripItem?>(null) }

    LaunchedEffect(Unit) { vm.loadFamilyData() }

    LiquidGlassBackdrop {
        Scaffold(
            containerColor = Color.Transparent,
            topBar = {
                LiquidTopBar(
                    title = "家庭共享空间",
                    subtitle = if (state.session.canEditFamily || state.session.isAdmin) "全家人实时同步记忆与出行" else "当前为只读权限",
                    navigation = {
                        GlassCircleButton(onClick = onBack) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回", modifier = Modifier.size(19.dp))
                        }
                    },
                    actions = {
                        if (state.session.canEditFamily || state.session.isAdmin) {
                            GlassCircleButton(
                                onClick = { showAddDialog = true },
                                accentBrush = liquidSapphireBrush(),
                                contentTint = Color.White
                            ) {
                                Icon(Icons.Default.Add, contentDescription = "新增", modifier = Modifier.size(20.dp))
                            }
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
            ) {
                LiquidSegmentedBar(
                    options = listOf("共享记忆 (${state.memories.size})", "共享行程 (${state.trips.size})"),
                    selectedIndex = tabIndex,
                    onSelect = { tabIndex = it },
                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 6.dp)
                )

                if (tabIndex == 0) {
                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(14.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        if (state.memories.isEmpty()) {
                            item {
                                GlassCard(modifier = Modifier.fillMaxWidth()) {
                                    Text(
                                        "这里存放全家共用的常用地点（如家庭住址、常用车站或机场）与生活习惯，AI 在对话里会自动记住它们。",
                                        color = LiquidTokens.InkSecondary,
                                        style = MaterialTheme.typography.bodyMedium
                                    )
                                }
                            }
                        }
                        items(state.memories, key = { it.id }) { m ->
                            GlassCard(
                                modifier = Modifier.fillMaxWidth(),
                                contentPadding = PaddingValues(16.dp)
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.Top
                                ) {
                                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(5.dp)) {
                                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                            Text(m.title, fontSize = 16.sp, fontWeight = FontWeight.Bold, color = LiquidTokens.InkPrimary)
                                            GlassBadge(
                                                text = when (m.category) {
                                                    "place" -> "地点"
                                                    "preference" -> "偏好"
                                                    else -> "备注"
                                                },
                                                containerColor = LiquidTokens.SapphireSoft,
                                                contentColor = LiquidTokens.SapphireText
                                            )
                                        }
                                        Text(m.content, style = MaterialTheme.typography.bodyMedium, color = LiquidTokens.InkSecondary)
                                    }
                                    if (state.session.canEditFamily || state.session.isAdmin) {
                                        IconButton(onClick = { pendingDeleteMemory = m }, modifier = Modifier.size(34.dp)) {
                                            Icon(Icons.Default.Delete, contentDescription = "删除记忆", tint = LiquidTokens.InkMuted, modifier = Modifier.size(18.dp))
                                        }
                                    }
                                }
                            }
                        }
                    }
                } else {
                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(14.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        if (state.trips.isEmpty()) {
                            item {
                                GlassCard(modifier = Modifier.fillMaxWidth()) {
                                    Text(
                                        "买好高铁票或机票后，把截图发给 AI 让它帮你存进来，或点右上角 + 手动记录，全家人打开都能看到，出发前自动提醒天气。",
                                        color = LiquidTokens.InkSecondary,
                                        style = MaterialTheme.typography.bodyMedium
                                    )
                                }
                            }
                        }
                        items(state.trips, key = { it.id }) { t ->
                            GlassCard(
                                modifier = Modifier.fillMaxWidth(),
                                highlighted = true,
                                contentPadding = PaddingValues(16.dp)
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.Top
                                ) {
                                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(5.dp)) {
                                        GlassBadge(
                                            text = t.tripDate,
                                            containerColor = LiquidTokens.EmeraldSoft,
                                            contentColor = LiquidTokens.EmeraldLive
                                        )
                                        Text(t.title, fontSize = 16.5.sp, fontWeight = FontWeight.Bold, color = LiquidTokens.InkPrimary)
                                        if (t.origin.isNotBlank() || t.destination.isNotBlank() || t.trainOrFlight.isNotBlank()) {
                                            Text(
                                                "${t.origin} → ${t.destination}  ${t.trainOrFlight}".trim(),
                                                style = MaterialTheme.typography.bodyMedium,
                                                fontWeight = FontWeight.SemiBold,
                                                color = LiquidTokens.SapphireText
                                            )
                                        }
                                        if (t.details.isNotBlank() || t.passengerNote.isNotBlank()) {
                                            Text("${t.passengerNote} ${t.details}".trim(), style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkSecondary)
                                        }
                                    }
                                    if (state.session.canEditFamily || state.session.isAdmin) {
                                        IconButton(onClick = { pendingDeleteTrip = t }, modifier = Modifier.size(34.dp)) {
                                            Icon(Icons.Default.Delete, contentDescription = "删除行程", tint = LiquidTokens.InkMuted, modifier = Modifier.size(18.dp))
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (showAddDialog) {
        val fieldShape = RoundedCornerShape(14.dp)
        val fColors = liquidTextFieldColors()
        if (tabIndex == 0) {
            var title by remember { mutableStateOf("") }
            var content by remember { mutableStateOf("") }
            AlertDialog(
                onDismissRequest = { showAddDialog = false },
                containerColor = Color(0xF5F7FAFE),
                shape = RoundedCornerShape(26.dp),
                title = { Text("新增家庭共享记忆", fontWeight = FontWeight.Bold) },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        OutlinedTextField(value = title, onValueChange = { title = it }, label = { Text("标题（如 家里住址 / 出行偏好）") }, shape = fieldShape, colors = fColors)
                        OutlinedTextField(value = content, onValueChange = { content = it }, label = { Text("详细说明") }, shape = fieldShape, colors = fColors)
                    }
                },
                confirmButton = {
                    Button(
                        onClick = {
                            if (title.isNotBlank() && content.isNotBlank()) {
                                vm.addMemory("place", "ALL", title, content)
                                showAddDialog = false
                            }
                        },
                        shape = RoundedCornerShape(999.dp)
                    ) { Text("保存") }
                },
                dismissButton = { TextButton(onClick = { showAddDialog = false }) { Text("取消") } }
            )
        } else {
            var title by remember { mutableStateOf("") }
            var date by remember { mutableStateOf(LocalDate.now().toString()) }
            var origin by remember { mutableStateOf("") }
            var dest by remember { mutableStateOf("") }
            var code by remember { mutableStateOf("") }
            var details by remember { mutableStateOf("") }
            AlertDialog(
                onDismissRequest = { showAddDialog = false },
                containerColor = Color(0xF5F7FAFE),
                shape = RoundedCornerShape(26.dp),
                title = { Text("新增共享行程", fontWeight = FontWeight.Bold) },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(value = title, onValueChange = { title = it }, label = { Text("标题") }, shape = fieldShape, colors = fColors)
                        OutlinedTextField(value = date, onValueChange = { date = it }, label = { Text("日期 YYYY-MM-DD") }, shape = fieldShape, colors = fColors)
                        OutlinedTextField(value = origin, onValueChange = { origin = it }, label = { Text("出发站") }, shape = fieldShape, colors = fColors)
                        OutlinedTextField(value = dest, onValueChange = { dest = it }, label = { Text("到达站") }, shape = fieldShape, colors = fColors)
                        OutlinedTextField(value = code, onValueChange = { code = it }, label = { Text("车次/航班") }, shape = fieldShape, colors = fColors)
                        OutlinedTextField(value = details, onValueChange = { details = it }, label = { Text("时间与备注") }, shape = fieldShape, colors = fColors)
                    }
                },
                confirmButton = {
                    Button(
                        onClick = {
                            if (title.isNotBlank() && date.isNotBlank()) {
                                vm.addTrip(title, date, origin, dest, code, details)
                                showAddDialog = false
                            }
                        },
                        shape = RoundedCornerShape(999.dp)
                    ) { Text("保存") }
                },
                dismissButton = { TextButton(onClick = { showAddDialog = false }) { Text("取消") } }
            )
        }
    }

    pendingDeleteMemory?.let { mem ->
        AlertDialog(
            onDismissRequest = { pendingDeleteMemory = null },
            containerColor = Color(0xF5F7FAFE),
            shape = RoundedCornerShape(26.dp),
            title = { Text("确认删除共享记忆？", fontWeight = FontWeight.Bold) },
            text = { Text("删除「${mem.title}」后全家人及 AI 将不再记住该条目，确定删除吗？") },
            confirmButton = {
                Button(
                    onClick = {
                        vm.deleteMemory(mem.id)
                        pendingDeleteMemory = null
                    },
                    shape = RoundedCornerShape(999.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = LiquidTokens.CoralEnd, contentColor = Color.White)
                ) { Text("确认删除") }
            },
            dismissButton = { TextButton(onClick = { pendingDeleteMemory = null }) { Text("取消") } }
        )
    }

    pendingDeleteTrip?.let { trip ->
        AlertDialog(
            onDismissRequest = { pendingDeleteTrip = null },
            containerColor = Color(0xF5F7FAFE),
            shape = RoundedCornerShape(26.dp),
            title = { Text("确认删除共享行程？", fontWeight = FontWeight.Bold) },
            text = { Text("确定要删除「${trip.tripDate} · ${trip.title}」吗？") },
            confirmButton = {
                Button(
                    onClick = {
                        vm.deleteTrip(trip.id)
                        pendingDeleteTrip = null
                    },
                    shape = RoundedCornerShape(999.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = LiquidTokens.CoralEnd, contentColor = Color.White)
                ) { Text("确认删除") }
            },
            dismissButton = { TextButton(onClick = { pendingDeleteTrip = null }) { Text("取消") } }
        )
    }
}
