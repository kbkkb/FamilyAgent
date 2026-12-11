package com.familyagent.app.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.PersonAdd
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Share
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Switch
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.familyagent.app.data.FamilyDeviceItem
import com.familyagent.app.data.FamilyMemberItem
import com.familyagent.app.data.InviteCodeItem
import com.familyagent.app.ui.theme.GlassBadge
import com.familyagent.app.ui.theme.GlassCard
import com.familyagent.app.ui.theme.GlassCircleButton
import com.familyagent.app.ui.theme.LiquidGlassBackdrop
import com.familyagent.app.ui.theme.LiquidPrimaryButton
import com.familyagent.app.ui.theme.LiquidSegmentedBar
import com.familyagent.app.ui.theme.LiquidTokens
import com.familyagent.app.ui.theme.LiquidTopBar
import com.familyagent.app.ui.theme.liquidTextFieldColors

@Composable
fun MemberAdminScreen(
    vm: ChatViewModel,
    onBack: () -> Unit
) {
    val context = LocalContext.current
    val state by vm.state.collectAsState()
    val snackbarHost = remember { SnackbarHostState() }
    val isAdmin = state.session.isAdmin

    var selectedTab by remember { mutableIntStateOf(0) }
    var nameHint by remember { mutableStateOf("") }
    var inviteRole by remember { mutableStateOf("member") }
    var ttlMinutes by remember { mutableIntStateOf(30) }

    var pendingRevokeInvite by remember { mutableStateOf<InviteCodeItem?>(null) }
    var pendingPromoteMember by remember { mutableStateOf<FamilyMemberItem?>(null) }
    var pendingDisableMember by remember { mutableStateOf<FamilyMemberItem?>(null) }
    var pendingDeleteMember by remember { mutableStateOf<FamilyMemberItem?>(null) }
    var pendingRevokeDevice by remember { mutableStateOf<FamilyDeviceItem?>(null) }
    var pendingDeleteDevice by remember { mutableStateOf<FamilyDeviceItem?>(null) }

    LaunchedEffect(Unit) {
        vm.refreshAll()
        vm.loadMemberAdminData()
    }

    LaunchedEffect(isAdmin) {
        if (!isAdmin) {
            selectedTab = 0
            inviteRole = "member"
        }
    }

    LaunchedEffect(state.errorToast) {
        val msg = state.errorToast
        if (!msg.isNullOrBlank()) {
            snackbarHost.showSnackbar(msg)
            vm.clearErrorToast()
        }
    }

    LiquidGlassBackdrop {
        Scaffold(
            containerColor = Color.Transparent,
            snackbarHost = { SnackbarHost(snackbarHost) },
            topBar = {
                LiquidTopBar(
                    title = if (isAdmin) "成员权限与拉人" else "邀请新家庭成员",
                    subtitle = if (isAdmin) "免 SSH 隧道 · 手机端即时生效" else "一次性普通成员邀请码",
                    navigation = {
                        GlassCircleButton(onClick = onBack) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回", modifier = Modifier.size(19.dp))
                        }
                    },
                    actions = {
                        GlassCircleButton(onClick = { vm.loadMemberAdminData() }) {
                            Icon(Icons.Default.Refresh, contentDescription = "刷新", modifier = Modifier.size(19.dp))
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
                if (state.isMemberAdminBusy) {
                    LinearProgressIndicator(
                        color = LiquidTokens.SapphireEnd,
                        trackColor = Color.Transparent,
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp)
                    )
                }

                if (isAdmin) {
                    LiquidSegmentedBar(
                        options = listOf(
                            "邀请拉人",
                            "成员 (${state.familyMembers.size})",
                            "设备 (${state.familyDevices.count { it.revokedAt.isBlank() }})"
                        ),
                        selectedIndex = selectedTab,
                        onSelect = { selectedTab = it },
                        modifier = Modifier.padding(horizontal = 14.dp, vertical = 6.dp)
                    )
                }

                when (selectedTab) {
                    0 -> InviteTabContent(
                        serverUrl = state.session.serverUrl,
                        isAdmin = isAdmin,
                        isBusy = state.isMemberAdminBusy,
                        nameHint = nameHint,
                        onNameHintChange = { nameHint = it },
                        inviteRole = inviteRole,
                        onInviteRoleChange = { inviteRole = it },
                        ttlMinutes = ttlMinutes,
                        onTtlChange = { ttlMinutes = it },
                        latestInvite = state.latestInvite,
                        invites = state.invites,
                        onCreate = {
                            vm.createFamilyInvite(nameHint, if (isAdmin) inviteRole else "member", ttlMinutes)
                            nameHint = ""
                        },
                        onCopy = { code ->
                            val plain = code.replace("-", "")
                            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                            cm.setPrimaryClip(ClipData.newPlainText("FamilyAgentInvite", plain))
                            Toast.makeText(context, "已复制 8 位邀请码：$plain", Toast.LENGTH_SHORT).show()
                        },
                        onCopyFull = { inv ->
                            val text = buildInviteShareText(state.session.serverUrl, inv, ttlMinutes)
                            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                            cm.setPrimaryClip(ClipData.newPlainText("FamilyAgentInviteFull", text))
                            Toast.makeText(context, "已复制完整配对文案（含地址与一键链接）", Toast.LENGTH_SHORT).show()
                        },
                        onShare = { inv ->
                            shareInvite(context, state.session.serverUrl, inv, ttlMinutes)
                        },
                        onRequestRevoke = { pendingRevokeInvite = it }
                    )

                    1 -> MembersTabContent(
                        currentUserId = state.session.userId,
                        members = state.familyMembers,
                        onToggleRole = { member, toAdmin ->
                            if (toAdmin) {
                                pendingPromoteMember = member
                            } else {
                                vm.updateMemberPermissions(
                                    member.id,
                                    role = "member",
                                    canInvite = member.canInvite,
                                    canEditFamily = member.canEditFamily
                                )
                            }
                        },
                        onToggleCanInvite = { member, enabled ->
                            vm.updateMemberPermissions(member.id, canInvite = enabled)
                        },
                        onToggleCanEdit = { member, enabled ->
                            vm.updateMemberPermissions(member.id, canEditFamily = enabled)
                        },
                        onToggleDisabled = { member, disable ->
                            if (disable) pendingDisableMember = member
                            else vm.updateMemberPermissions(member.id, disabled = false)
                        },
                        onIssueReloginCode = { member ->
                            vm.createFamilyInvite(
                                displayNameHint = member.displayName,
                                role = member.role,
                                ttlMinutes = ttlMinutes,
                                targetUserId = member.id
                            )
                            selectedTab = 0
                        },
                        onRequestDelete = { pendingDeleteMember = it }
                    )

                    2 -> DevicesTabContent(
                        currentDeviceId = state.session.deviceId,
                        devices = state.familyDevices,
                        onRequestRevoke = { pendingRevokeDevice = it },
                        onRequestDelete = { pendingDeleteDevice = it }
                    )
                }
            }
        }
    }

    pendingRevokeInvite?.let { inv ->
        AlertDialog(
            onDismissRequest = { pendingRevokeInvite = null },
            containerColor = Color(0xF5F7FAFE),
            shape = RoundedCornerShape(26.dp),
            title = { Text("撤销该邀请码？", fontWeight = FontWeight.Bold) },
            text = { Text("撤销后邀请码 ${inv.code} 将立即失效，无法再用于绑定新手机。") },
            confirmButton = {
                Button(
                    onClick = {
                        vm.revokeFamilyInvite(inv.code)
                        pendingRevokeInvite = null
                    },
                    shape = RoundedCornerShape(999.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = LiquidTokens.CoralEnd, contentColor = Color.White)
                ) { Text("确认撤销") }
            },
            dismissButton = { TextButton(onClick = { pendingRevokeInvite = null }) { Text("取消") } }
        )
    }

    pendingPromoteMember?.let { member ->
        AlertDialog(
            onDismissRequest = { pendingPromoteMember = null },
            containerColor = Color(0xF5F7FAFE),
            shape = RoundedCornerShape(26.dp),
            title = { Text("设为家庭管理员？", fontWeight = FontWeight.Bold) },
            text = { Text("授予「${member.displayName}」管理员权限后，对方可在手机 App 直接签发邀请码（含管理员码）、调整其他成员权限及踢出设备（无法修改初始主管理员）。确认继续？") },
            confirmButton = {
                Button(
                    onClick = {
                        vm.updateMemberPermissions(member.id, role = "admin")
                        pendingPromoteMember = null
                    },
                    shape = RoundedCornerShape(999.dp)
                ) { Text("确认授权") }
            },
            dismissButton = { TextButton(onClick = { pendingPromoteMember = null }) { Text("取消") } }
        )
    }

    pendingDisableMember?.let { member ->
        AlertDialog(
            onDismissRequest = { pendingDisableMember = null },
            containerColor = Color(0xF5F7FAFE),
            shape = RoundedCornerShape(26.dp),
            title = { Text("禁用该成员账号？", fontWeight = FontWeight.Bold) },
            text = { Text("禁用后「${member.displayName}」的所有设备将立即无法对话和访问接口，后续可随时恢复启用。") },
            confirmButton = {
                Button(
                    onClick = {
                        vm.updateMemberPermissions(member.id, disabled = true)
                        pendingDisableMember = null
                    },
                    shape = RoundedCornerShape(999.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = LiquidTokens.CoralEnd, contentColor = Color.White)
                ) { Text("确认禁用") }
            },
            dismissButton = { TextButton(onClick = { pendingDisableMember = null }) { Text("取消") } }
        )
    }

    pendingRevokeDevice?.let { dev ->
        AlertDialog(
            onDismissRequest = { pendingRevokeDevice = null },
            containerColor = Color(0xF5F7FAFE),
            shape = RoundedCornerShape(26.dp),
            title = { Text("踢出该在线设备？", fontWeight = FontWeight.Bold) },
            text = { Text("确认立即吊销「${dev.userDisplayName}」的设备「${dev.deviceName}」吗？吊销后需重新用邀请码配对。") },
            confirmButton = {
                Button(
                    onClick = {
                        vm.revokeFamilyDevice(dev.id)
                        pendingRevokeDevice = null
                    },
                    shape = RoundedCornerShape(999.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = LiquidTokens.CoralEnd, contentColor = Color.White)
                ) { Text("确认踢出") }
            },
            dismissButton = { TextButton(onClick = { pendingRevokeDevice = null }) { Text("取消") } }
        )
    }

    pendingDeleteMember?.let { member ->
        AlertDialog(
            onDismissRequest = { pendingDeleteMember = null },
            containerColor = Color(0xF5F7FAFE),
            shape = RoundedCornerShape(26.dp),
            title = { Text("彻底删除该成员？", fontWeight = FontWeight.Bold) },
            text = { Text("删除「${member.displayName}」将永久清除其全部对话记录、个人画像、公交收藏与绑定设备且不可恢复。\n若想保留历史记录请点「禁用」，或在电脑端 Web 后台先将其记录合并至其他成员。") },
            confirmButton = {
                Button(
                    onClick = {
                        vm.deleteFamilyMember(member.id)
                        pendingDeleteMember = null
                    },
                    shape = RoundedCornerShape(999.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = LiquidTokens.CoralEnd, contentColor = Color.White)
                ) { Text("彻底删除") }
            },
            dismissButton = { TextButton(onClick = { pendingDeleteMember = null }) { Text("取消") } }
        )
    }

    pendingDeleteDevice?.let { dev ->
        AlertDialog(
            onDismissRequest = { pendingDeleteDevice = null },
            containerColor = Color(0xF5F7FAFE),
            shape = RoundedCornerShape(26.dp),
            title = { Text("删除该设备记录？", fontWeight = FontWeight.Bold) },
            text = { Text("确认删除「${dev.userDisplayName}」的设备「${dev.deviceName}」吗？若该设备仍在登录将立即失效。") },
            confirmButton = {
                Button(
                    onClick = {
                        vm.deleteFamilyDevice(dev.id)
                        pendingDeleteDevice = null
                    },
                    shape = RoundedCornerShape(999.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = LiquidTokens.CoralEnd, contentColor = Color.White)
                ) { Text("确认删除") }
            },
            dismissButton = { TextButton(onClick = { pendingDeleteDevice = null }) { Text("取消") } }
        )
    }
}

@Composable
private fun InviteTabContent(
    serverUrl: String,
    isAdmin: Boolean,
    isBusy: Boolean,
    nameHint: String,
    onNameHintChange: (String) -> Unit,
    inviteRole: String,
    onInviteRoleChange: (String) -> Unit,
    ttlMinutes: Int,
    onTtlChange: (Int) -> Unit,
    latestInvite: InviteCodeItem?,
    invites: List<InviteCodeItem>,
    onCreate: () -> Unit,
    onCopy: (String) -> Unit,
    onCopyFull: (InviteCodeItem) -> Unit,
    onShare: (InviteCodeItem) -> Unit,
    onRequestRevoke: (InviteCodeItem) -> Unit
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        item {
            GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(18.dp)) {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text("生成一次性家庭邀请码", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                    Text(
                        text = if (isAdmin) "无需电脑和 SSH 隧道，出门也能直接给家人发邀请码绑定手机。"
                        else "管理员已授予你拉人权限，可生成一次性普通成员邀请码。",
                        style = MaterialTheme.typography.bodySmall,
                        color = LiquidTokens.InkSecondary
                    )
                    OutlinedTextField(
                        value = nameHint,
                        onValueChange = onNameHintChange,
                        label = { Text("称呼提示（可选）") },
                        placeholder = { Text("如：爸爸 / 妈妈 / 表弟") },
                        singleLine = true,
                        shape = RoundedCornerShape(15.dp),
                        colors = liquidTextFieldColors(),
                        modifier = Modifier.fillMaxWidth()
                    )
                    if (isAdmin) {
                        Text("对方初始角色", style = MaterialTheme.typography.labelLarge)
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            FilterChip(
                                selected = inviteRole == "member",
                                onClick = { onInviteRoleChange("member") },
                                shape = RoundedCornerShape(999.dp),
                                label = { Text("普通成员（推荐）") }
                            )
                            FilterChip(
                                selected = inviteRole == "admin",
                                onClick = { onInviteRoleChange("admin") },
                                shape = RoundedCornerShape(999.dp),
                                label = { Text("家庭管理员") }
                            )
                        }
                    }
                    Text("有效期", style = MaterialTheme.typography.labelLarge)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        listOf(10 to "10分钟", 30 to "30分钟", 120 to "2小时", 1440 to "24小时").forEach { (mins, label) ->
                            FilterChip(
                                selected = ttlMinutes == mins,
                                onClick = { onTtlChange(mins) },
                                shape = RoundedCornerShape(999.dp),
                                label = { Text(label) }
                            )
                        }
                    }
                    LiquidPrimaryButton(
                        onClick = onCreate,
                        enabled = !isBusy,
                        height = 48.dp,
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Icon(Icons.Default.PersonAdd, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("一键生成邀请码", fontWeight = FontWeight.Bold, fontSize = 15.sp)
                    }
                }
            }
        }

        if (latestInvite != null) {
            item {
                GlassCard(
                    modifier = Modifier.fillMaxWidth(),
                    highlighted = true,
                    elevation = 14.dp,
                    contentPadding = PaddingValues(20.dp)
                ) {
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        GlassBadge(
                            text = if (latestInvite.targetUserId.isNotBlank()) {
                                "换机重登码 · 恢复「${latestInvite.targetUserName.ifBlank { latestInvite.displayNameHint }}」原记录"
                            } else {
                                "一次性有效 · 免输横杠"
                            },
                            containerColor = if (latestInvite.targetUserId.isNotBlank()) LiquidTokens.SapphireSoft else LiquidTokens.EmeraldSoft,
                            contentColor = if (latestInvite.targetUserId.isNotBlank()) LiquidTokens.SapphireText else LiquidTokens.EmeraldLive
                        )
                        Text(
                            text = latestInvite.code,
                            fontSize = 30.sp,
                            fontWeight = FontWeight.ExtraBold,
                            fontFamily = FontFamily.Monospace,
                            letterSpacing = 2.5.sp,
                            color = LiquidTokens.SapphireText
                        )
                        Text(
                            text = "服务器：$serverUrl",
                            style = MaterialTheme.typography.bodySmall,
                            color = LiquidTokens.InkSecondary
                        )
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            OutlinedButton(
                                onClick = { onCopy(latestInvite.code) },
                                shape = RoundedCornerShape(999.dp),
                                modifier = Modifier.weight(1f)
                            ) {
                                Icon(Icons.Default.ContentCopy, contentDescription = null, modifier = Modifier.size(15.dp))
                                Spacer(Modifier.width(4.dp))
                                Text("复制 8 位码", fontSize = 13.sp)
                            }
                            OutlinedButton(
                                onClick = { onCopyFull(latestInvite) },
                                shape = RoundedCornerShape(999.dp),
                                modifier = Modifier.weight(1f)
                            ) {
                                Icon(Icons.Default.ContentCopy, contentDescription = null, modifier = Modifier.size(15.dp))
                                Spacer(Modifier.width(4.dp))
                                Text("复制配对文案", fontSize = 13.sp)
                            }
                        }
                        LiquidPrimaryButton(
                            onClick = { onShare(latestInvite) },
                            height = 42.dp,
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Icon(Icons.Default.Share, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("发给家人（系统分享）", fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                        }
                    }
                }
            }
        }

        item {
            Text(
                text = "最近签发的邀请码 (${invites.size})",
                style = MaterialTheme.typography.labelLarge,
                fontWeight = FontWeight.Bold,
                color = LiquidTokens.InkSecondary,
                modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp)
            )
        }

        if (invites.isEmpty()) {
            item {
                Text("暂无邀请码记录。", style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkMuted, modifier = Modifier.padding(horizontal = 4.dp))
            }
        } else {
            items(invites, key = { it.code }) { inv ->
                val isUsed = inv.usedBy.isNotBlank()
                GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                Text(inv.code, fontFamily = FontFamily.Monospace, fontWeight = FontWeight.Bold, fontSize = 15.sp)
                                if (inv.targetUserId.isNotBlank()) {
                                    GlassBadge(
                                        text = "重登",
                                        containerColor = LiquidTokens.SapphireSoft,
                                        contentColor = LiquidTokens.SapphireText
                                    )
                                }
                                GlassBadge(
                                    text = if (inv.role == "admin") "管理员" else "成员",
                                    containerColor = if (inv.role == "admin") Color(0x26D97706) else Color(0x1F64748B),
                                    contentColor = if (inv.role == "admin") Color(0xFFB45309) else LiquidTokens.InkSecondary
                                )
                                GlassBadge(
                                    text = if (isUsed) "已使用" else "待使用",
                                    containerColor = if (isUsed) Color(0x1A64748B) else LiquidTokens.EmeraldSoft,
                                    contentColor = if (isUsed) LiquidTokens.InkMuted else LiquidTokens.EmeraldLive
                                )
                            }
                            val sub = listOfNotNull(
                                inv.displayNameHint.takeIf { it.isNotBlank() }?.let { "给：$it" },
                                inv.expiresAt.take(16).replace("T", " ").takeIf { it.isNotBlank() }?.let { "UTC 截止 $it" }
                            ).joinToString(" · ")
                            if (sub.isNotBlank()) {
                                Text(sub, style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkMuted)
                            }
                        }
                        if (!isUsed) {
                            Row {
                                IconButton(onClick = { onShare(inv) }, modifier = Modifier.size(34.dp)) {
                                    Icon(Icons.Default.Share, contentDescription = "分享邀请码", tint = LiquidTokens.SapphireEnd, modifier = Modifier.size(18.dp))
                                }
                                IconButton(onClick = { onRequestRevoke(inv) }, modifier = Modifier.size(34.dp)) {
                                    Icon(Icons.Default.Delete, contentDescription = "撤销邀请码", tint = LiquidTokens.CoralEnd, modifier = Modifier.size(18.dp))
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

@Composable
private fun MembersTabContent(
    currentUserId: String,
    members: List<FamilyMemberItem>,
    onToggleRole: (FamilyMemberItem, Boolean) -> Unit,
    onToggleCanInvite: (FamilyMemberItem, Boolean) -> Unit,
    onToggleCanEdit: (FamilyMemberItem, Boolean) -> Unit,
    onToggleDisabled: (FamilyMemberItem, Boolean) -> Unit,
    onIssueReloginCode: (FamilyMemberItem) -> Unit,
    onRequestDelete: (FamilyMemberItem) -> Unit
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        items(members, key = { it.id }) { m ->
            val isSelf = m.id == currentUserId
            val locked = isSelf || m.isPrimaryAdmin
            val isAdm = m.role == "admin"
            GlassCard(modifier = Modifier.fillMaxWidth(), highlighted = isAdm && !m.disabled, contentPadding = PaddingValues(16.dp)) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text(m.displayName, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                            GlassBadge(
                                text = when {
                                    m.disabled -> "已禁用"
                                    m.isPrimaryAdmin -> "主管理员"
                                    isAdm -> "管理员"
                                    m.canInvite -> "成员 · 可拉人"
                                    else -> "普通成员"
                                },
                                containerColor = when {
                                    m.disabled -> LiquidTokens.CoralSoft
                                    m.isPrimaryAdmin || isAdm -> LiquidTokens.SapphireSoft
                                    else -> Color(0x1A64748B)
                                },
                                contentColor = when {
                                    m.disabled -> LiquidTokens.CoralEnd
                                    m.isPrimaryAdmin || isAdm -> LiquidTokens.SapphireText
                                    else -> LiquidTokens.InkSecondary
                                }
                            )
                            if (isSelf) {
                                Text("(我)", style = MaterialTheme.typography.labelSmall, color = LiquidTokens.SapphireText, fontWeight = FontWeight.SemiBold)
                            }
                        }
                        if (!locked) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                TextButton(onClick = { onToggleDisabled(m, !m.disabled) }) {
                                    Text(
                                        text = if (m.disabled) "启用" else "禁用",
                                        color = if (m.disabled) LiquidTokens.SapphireEnd else LiquidTokens.InkSecondary,
                                        fontWeight = FontWeight.SemiBold
                                    )
                                }
                                TextButton(onClick = { onRequestDelete(m) }) {
                                    Text(
                                        text = "删除",
                                        color = LiquidTokens.CoralEnd,
                                        fontWeight = FontWeight.SemiBold
                                    )
                                }
                            }
                        }
                    }

                    if (!m.disabled && (!m.isPrimaryAdmin || isSelf)) {
                        OutlinedButton(
                            onClick = { onIssueReloginCode(m) },
                            shape = RoundedCornerShape(999.dp),
                            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp)
                        ) {
                            Text("签发换机重登码（保留全部记录）", fontSize = 12.5.sp)
                        }
                    }

                    if (locked) {
                        Text(
                            text = if (m.isPrimaryAdmin) "初始主管理员账号受保护，仅可在 Web 管理后台修改。" else "为防止误锁死，不能在手机端调整自己的角色与状态。",
                            style = MaterialTheme.typography.bodySmall,
                            color = LiquidTokens.InkMuted
                        )
                    } else {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            FilterChip(
                                selected = !isAdm,
                                onClick = { if (isAdm) onToggleRole(m, false) },
                                shape = RoundedCornerShape(999.dp),
                                label = { Text("普通成员") }
                            )
                            FilterChip(
                                selected = isAdm,
                                onClick = { if (!isAdm) onToggleRole(m, true) },
                                shape = RoundedCornerShape(999.dp),
                                label = { Text("家庭管理员") }
                            )
                        }
                        HorizontalDivider(color = LiquidTokens.Hairline)
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text("允许帮忙邀请新成员", style = MaterialTheme.typography.bodyMedium)
                                Text("普通成员开启后仅可签发普通成员码", style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkSecondary)
                            }
                            Switch(
                                checked = isAdm || m.canInvite,
                                enabled = !isAdm,
                                onCheckedChange = { onToggleCanInvite(m, it) }
                            )
                        }
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text("允许编辑家庭共享记忆与行程", style = MaterialTheme.typography.bodyMedium)
                                Text("关闭后仅可查看，防止误删全家记录", style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkSecondary)
                            }
                            Switch(
                                checked = isAdm || m.canEditFamily,
                                enabled = !isAdm,
                                onCheckedChange = { onToggleCanEdit(m, it) }
                            )
                        }
                    }
                }
            }
        }
        item { Spacer(Modifier.height(14.dp)) }
    }
}

@Composable
private fun DevicesTabContent(
    currentDeviceId: String,
    devices: List<FamilyDeviceItem>,
    onRequestRevoke: (FamilyDeviceItem) -> Unit,
    onRequestDelete: (FamilyDeviceItem) -> Unit
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(14.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        items(devices, key = { it.id }) { d ->
            val isRevoked = d.revokedAt.isNotBlank()
            val isSelfDev = d.id == currentDeviceId
            GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(15.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text(d.deviceName, fontWeight = FontWeight.Bold)
                            if (isSelfDev) {
                                GlassBadge(text = "本机", containerColor = LiquidTokens.SapphireSoft, contentColor = LiquidTokens.SapphireText)
                            }
                            if (isRevoked) {
                                GlassBadge(text = "已吊销", containerColor = LiquidTokens.CoralSoft, contentColor = LiquidTokens.CoralEnd)
                            }
                        }
                        Text("成员：${d.userDisplayName.ifBlank { d.userId }}", style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkSecondary)
                        Text(
                            "IP：${d.lastIp.ifBlank { "-" }} · 活跃：${d.lastSeenAt.take(16).replace("T", " ")}",
                            style = MaterialTheme.typography.labelSmall,
                            color = LiquidTokens.InkMuted
                        )
                    }
                    when {
                        isSelfDev -> GlassBadge(text = "使用中", containerColor = LiquidTokens.EmeraldSoft, contentColor = LiquidTokens.EmeraldLive)
                        isRevoked -> OutlinedButton(
                            onClick = { onRequestDelete(d) },
                            shape = RoundedCornerShape(999.dp),
                            colors = ButtonDefaults.outlinedButtonColors(contentColor = LiquidTokens.CoralEnd)
                        ) { Text("删除") }
                        else -> Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            OutlinedButton(
                                onClick = { onRequestRevoke(d) },
                                shape = RoundedCornerShape(999.dp)
                            ) { Text("踢出") }
                            OutlinedButton(
                                onClick = { onRequestDelete(d) },
                                shape = RoundedCornerShape(999.dp),
                                colors = ButtonDefaults.outlinedButtonColors(contentColor = LiquidTokens.CoralEnd)
                            ) { Text("删除") }
                        }
                    }
                }
            }
        }
        item { Spacer(Modifier.height(14.dp)) }
    }
}

private fun buildInviteShareText(serverUrl: String, inv: InviteCodeItem, ttlMinutes: Int): String {
    val plain = inv.code.replace("-", "")
    val cleanUrl = serverUrl.trim().trimEnd('/')
    val deepLink = "familyagent://pair?server=${Uri.encode(cleanUrl)}&code=${Uri.encode(plain)}"
    val roleLabel = if (inv.role == "admin") "家庭管理员" else "家庭成员"
    val header = if (inv.targetUserId.isNotBlank()) {
        val targetName = inv.targetUserName.ifBlank { inv.displayNameHint }
        "FamilyAgent 换机重登码（恢复原成员「$targetName」的全部记录与收藏）："
    } else {
        val hint = if (inv.displayNameHint.isNotBlank()) "${inv.displayNameHint}，" else ""
        "${hint}邀请你加入 FamilyAgent（身份：$roleLabel）："
    }
    return "$header\n" +
        "1. 服务器地址：$cleanUrl\n" +
        "2. 一次性邀请码：$plain（约 ${ttlMinutes} 分钟内有效，免输横杠）\n" +
        "3. 一键配对链接：$deepLink\n" +
        "复制本条消息后打开 FamilyAgent，点配对页「粘贴识别」即可自动填入。"
}

private fun shareInvite(context: Context, serverUrl: String, inv: InviteCodeItem, ttlMinutes: Int) {
    val text = buildInviteShareText(serverUrl, inv, ttlMinutes)
    val intent = Intent(Intent.ACTION_SEND).apply {
        type = "text/plain"
        putExtra(Intent.EXTRA_TEXT, text)
    }
    context.startActivity(Intent.createChooser(intent, "发送邀请码给家人"))
}
