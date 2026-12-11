package com.familyagent.app.ui

import android.util.Base64
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Home
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.familyagent.app.ui.theme.GlassCard
import com.familyagent.app.ui.theme.LiquidGlassBackdrop
import com.familyagent.app.ui.theme.LiquidPrimaryButton
import com.familyagent.app.ui.theme.LiquidTokens
import com.familyagent.app.ui.theme.liquidTextFieldColors

@Composable
fun PairingScreen(
    isBusy: Boolean,
    errorText: String?,
    onConnect: (serverUrl: String, inviteCode: String, displayName: String, p12Base64: String, p12Pass: String) -> Unit
) {
    val context = LocalContext.current
    var serverUrl by remember { mutableStateOf("http://127.0.0.1:8080") }
    var inviteCode by remember { mutableStateOf("") }
    var displayName by remember { mutableStateOf("") }
    var showMtls by remember { mutableStateOf(false) }
    var p12Base64 by remember { mutableStateOf("") }
    var p12FileName by remember { mutableStateOf("") }
    var p12Password by remember { mutableStateOf("") }

    val p12Picker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) {
            runCatching {
                context.contentResolver.openInputStream(uri)?.use { stream ->
                    val bytes = stream.readBytes()
                    p12Base64 = Base64.encodeToString(bytes, Base64.NO_WRAP)
                    p12FileName = uri.lastPathSegment ?: "client.p12"
                }
            }
        }
    }

    LiquidGlassBackdrop {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
                .imePadding()
                .padding(horizontal = 24.dp, vertical = 20.dp)
                .verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.Center,
            horizontalAlignment = Alignment.CenterHorizontally
        ) {
            val emblemShape = RoundedCornerShape(22.dp)
            Box(
                modifier = Modifier
                    .size(72.dp)
                    .shadow(18.dp, emblemShape, ambientColor = LiquidTokens.ShadowSapphire, spotColor = LiquidTokens.ShadowSapphire)
                    .clip(emblemShape)
                    .background(
                        Brush.linearGradient(
                            listOf(Color(0xFF5CB2FF), LiquidTokens.SapphireStart, LiquidTokens.SapphireEnd)
                        )
                    )
                    .border(
                        1.2.dp,
                        Brush.verticalGradient(listOf(Color.White.copy(alpha = 0.72f), Color.White.copy(alpha = 0.14f))),
                        emblemShape
                    ),
                contentAlignment = Alignment.Center
            ) {
                Icon(Icons.Default.Home, contentDescription = null, tint = Color.White, modifier = Modifier.size(36.dp))
            }

            Spacer(Modifier.height(16.dp))
            Text(
                text = "FamilyAgent",
                fontSize = 30.sp,
                fontWeight = FontWeight.ExtraBold,
                color = LiquidTokens.InkPrimary
            )
            Spacer(Modifier.height(6.dp))
            Text(
                text = "连接你自己的家庭私有 AI 助手\n多模态对话、语音通话与实时公交一站直达",
                style = MaterialTheme.typography.bodyMedium,
                color = LiquidTokens.InkSecondary,
                textAlign = TextAlign.Center
            )

            Spacer(Modifier.height(26.dp))
            GlassCard(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(28.dp),
                highlighted = true,
                elevation = 16.dp,
                contentPadding = PaddingValues(22.dp)
            ) {
                val fieldShape = RoundedCornerShape(16.dp)
                val colors = liquidTextFieldColors()

                OutlinedTextField(
                    value = serverUrl,
                    onValueChange = { serverUrl = it },
                    label = { Text("服务器地址") },
                    placeholder = { Text("https://fa.example.com 或 http://127.0.0.1:8080") },
                    singleLine = true,
                    shape = fieldShape,
                    colors = colors,
                    modifier = Modifier.fillMaxWidth()
                )
                Spacer(Modifier.height(12.dp))
                OutlinedTextField(
                    value = inviteCode,
                    onValueChange = { raw ->
                        inviteCode = raw.filter { it.isLetterOrDigit() }.uppercase().take(8)
                    },
                    label = { Text("家庭 8 位邀请码（免输横杠）") },
                    placeholder = { Text("如 XUUYTBU9") },
                    singleLine = true,
                    shape = fieldShape,
                    colors = colors,
                    modifier = Modifier.fillMaxWidth()
                )
                Spacer(Modifier.height(12.dp))
                OutlinedTextField(
                    value = displayName,
                    onValueChange = { displayName = it },
                    label = { Text("你的称呼（可选，如 爸 / 妈 / 小明）") },
                    singleLine = true,
                    shape = fieldShape,
                    colors = colors,
                    modifier = Modifier.fillMaxWidth()
                )

                Spacer(Modifier.height(6.dp))
                TextButton(onClick = { showMtls = !showMtls }) {
                    Text(
                        text = if (showMtls) "收起 mTLS 双向证书设置" else "高级选项：导入 mTLS 客户端证书 (.p12)",
                        fontSize = 13.sp
                    )
                }

                if (showMtls) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        OutlinedButton(onClick = { p12Picker.launch(arrayOf("*/*")) }, shape = RoundedCornerShape(999.dp)) {
                            Text(if (p12Base64.isBlank()) "选择 .p12 证书" else "重新选择")
                        }
                        Text(
                            text = if (p12FileName.isBlank()) "未选择" else "已载入：$p12FileName",
                            style = MaterialTheme.typography.bodySmall,
                            color = LiquidTokens.InkSecondary
                        )
                    }
                    Spacer(Modifier.height(10.dp))
                    OutlinedTextField(
                        value = p12Password,
                        onValueChange = { p12Password = it },
                        label = { Text("证书密码（若无密码留空）") },
                        visualTransformation = PasswordVisualTransformation(),
                        singleLine = true,
                        shape = fieldShape,
                        colors = colors,
                        modifier = Modifier.fillMaxWidth()
                    )
                }

                if (!errorText.isNullOrBlank()) {
                    Spacer(Modifier.height(10.dp))
                    Text(
                        text = errorText,
                        color = MaterialTheme.colorScheme.error,
                        style = MaterialTheme.typography.bodySmall
                    )
                }

                Spacer(Modifier.height(20.dp))
                LiquidPrimaryButton(
                    onClick = {
                        onConnect(serverUrl, inviteCode, displayName, p12Base64, p12Password)
                    },
                    enabled = !isBusy && serverUrl.isNotBlank() && inviteCode.isNotBlank(),
                    height = 50.dp,
                    modifier = Modifier.fillMaxWidth()
                ) {
                    if (isBusy) {
                        CircularProgressIndicator(
                            strokeWidth = 2.dp,
                            color = Color.White,
                            modifier = Modifier.size(20.dp)
                        )
                    } else {
                        Text("绑定并进入家庭空间", fontSize = 15.5.sp, fontWeight = FontWeight.Bold)
                    }
                }
            }
        }
    }
}
