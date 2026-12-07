package com.familyagent.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.familyagent.app.data.SharedMemoryItem
import com.familyagent.app.data.SharedTripItem
import java.time.LocalDate

@OptIn(ExperimentalMaterial3Api::class)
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

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text("家庭共享空间") },
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                }
            )
        },
        floatingActionButton = {
            FloatingActionButton(onClick = { showAddDialog = true }) {
                Icon(Icons.Default.Add, contentDescription = "新增")
            }
        }
    ) { padding ->
        Column(modifier = Modifier.fillMaxSize().padding(padding)) {
            TabRow(selectedTabIndex = tabIndex) {
                Tab(selected = tabIndex == 0, onClick = { tabIndex = 0 }, text = { Text("共享记忆 (${state.memories.size})") })
                Tab(selected = tabIndex == 1, onClick = { tabIndex = 1 }, text = { Text("共享行程 (${state.trips.size})") })
            }

            if (tabIndex == 0) {
                LazyColumn(
                    modifier = Modifier.fillMaxSize().padding(14.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    if (state.memories.isEmpty()) {
                        item {
                            Text(
                                "这里存放全家共用的常用地点（如家庭住址、常用车站或机场）与生活习惯，AI 在对话里会自动记住它们。",
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }
                    items(state.memories, key = { it.id }) { m ->
                        Card(modifier = Modifier.fillMaxWidth()) {
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(14.dp),
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(m.title, fontWeight = FontWeight.SemiBold)
                                    Spacer(Modifier.height(4.dp))
                                    Text(m.content, style = MaterialTheme.typography.bodyMedium)
                                }
                                IconButton(onClick = { pendingDeleteMemory = m }) {
                                    Icon(Icons.Default.Delete, contentDescription = "删除记忆")
                                }
                            }
                        }
                    }
                }
            } else {
                LazyColumn(
                    modifier = Modifier.fillMaxSize().padding(14.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    if (state.trips.isEmpty()) {
                        item {
                            Text(
                                "买好高铁票或机票后，把截图发给 AI 让它帮你存进来，或点右下角手动记录，全家人打开都能看到。",
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }
                    items(state.trips, key = { it.id }) { t ->
                        Card(modifier = Modifier.fillMaxWidth()) {
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(14.dp),
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text("${t.tripDate} · ${t.title}", fontWeight = FontWeight.SemiBold)
                                    if (t.origin.isNotBlank() || t.destination.isNotBlank() || t.trainOrFlight.isNotBlank()) {
                                        Text(
                                            "${t.origin} → ${t.destination}  ${t.trainOrFlight}",
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.primary
                                        )
                                    }
                                    if (t.details.isNotBlank() || t.passengerNote.isNotBlank()) {
                                        Spacer(Modifier.height(4.dp))
                                        Text("${t.passengerNote} ${t.details}".trim(), style = MaterialTheme.typography.bodyMedium)
                                    }
                                }
                                IconButton(onClick = { pendingDeleteTrip = t }) {
                                    Icon(Icons.Default.Delete, contentDescription = "删除行程")
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (showAddDialog) {
        if (tabIndex == 0) {
            var title by remember { mutableStateOf("") }
            var content by remember { mutableStateOf("") }
            AlertDialog(
                onDismissRequest = { showAddDialog = false },
                title = { Text("新增家庭共享记忆") },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(value = title, onValueChange = { title = it }, label = { Text("标题（如 家里住址 / 出行偏好）") })
                        OutlinedTextField(value = content, onValueChange = { content = it }, label = { Text("详细说明") })
                    }
                },
                confirmButton = {
                    TextButton(onClick = {
                        if (title.isNotBlank() && content.isNotBlank()) {
                            vm.addMemory("place", "ALL", title, content)
                            showAddDialog = false
                        }
                    }) { Text("保存") }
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
                title = { Text("新增共享行程") },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(value = title, onValueChange = { title = it }, label = { Text("标题") })
                        OutlinedTextField(value = date, onValueChange = { date = it }, label = { Text("日期 YYYY-MM-DD") })
                        OutlinedTextField(value = origin, onValueChange = { origin = it }, label = { Text("出发站") })
                        OutlinedTextField(value = dest, onValueChange = { dest = it }, label = { Text("到达站") })
                        OutlinedTextField(value = code, onValueChange = { code = it }, label = { Text("车次/航班") })
                        OutlinedTextField(value = details, onValueChange = { details = it }, label = { Text("时间与备注") })
                    }
                },
                confirmButton = {
                    TextButton(onClick = {
                        if (title.isNotBlank() && date.isNotBlank()) {
                            vm.addTrip(title, date, origin, dest, code, details)
                            showAddDialog = false
                        }
                    }) { Text("保存") }
                },
                dismissButton = { TextButton(onClick = { showAddDialog = false }) { Text("取消") } }
            )
        }
    }

    pendingDeleteMemory?.let { mem ->
        AlertDialog(
            onDismissRequest = { pendingDeleteMemory = null },
            title = { Text("确认删除共享记忆？") },
            text = { Text("删除「${mem.title}」后全家人及 AI 将不再记住该条目，确定删除吗？") },
            confirmButton = {
                Button(
                    onClick = {
                        vm.deleteMemory(mem.id)
                        pendingDeleteMemory = null
                    },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error,
                        contentColor = MaterialTheme.colorScheme.onError
                    )
                ) { Text("确认删除") }
            },
            dismissButton = { TextButton(onClick = { pendingDeleteMemory = null }) { Text("取消") } }
        )
    }

    pendingDeleteTrip?.let { trip ->
        AlertDialog(
            onDismissRequest = { pendingDeleteTrip = null },
            title = { Text("确认删除共享行程？") },
            text = { Text("确定要删除「${trip.tripDate} · ${trip.title}」吗？") },
            confirmButton = {
                Button(
                    onClick = {
                        vm.deleteTrip(trip.id)
                        pendingDeleteTrip = null
                    },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error,
                        contentColor = MaterialTheme.colorScheme.onError
                    )
                ) { Text("确认删除") }
            },
            dismissButton = { TextButton(onClick = { pendingDeleteTrip = null }) { Text("取消") } }
        )
    }
}
