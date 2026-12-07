package com.familyagent.app.ui

import android.util.Base64
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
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
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp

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

    Scaffold { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .padding(24.dp)
                .verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.Center
        ) {
            Text(
                text = "FamilyAgent",
                style = MaterialTheme.typography.headlineLarge,
                fontWeight = FontWeight.Bold,
                color = MaterialTheme.colorScheme.primary
            )
            Spacer(Modifier.height(6.dp))
            Text(
                text = "连接你自己的家庭私有 AI 服务器，无需科学上网即可使用多模态对话与出行查询。",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )

            Spacer(Modifier.height(24.dp))
            Card(modifier = Modifier.fillMaxWidth()) {
                Column(modifier = Modifier.padding(18.dp)) {
                    OutlinedTextField(
                        value = serverUrl,
                        onValueChange = { serverUrl = it },
                        label = { Text("服务器地址") },
                        placeholder = { Text("https://fa.example.com 或 http://127.0.0.1:8080") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    Spacer(Modifier.height(12.dp))
                    OutlinedTextField(
                        value = inviteCode,
                        onValueChange = { raw ->
                            // Automatically strip hyphens & spaces so users just type/paste 8 alphanumeric chars
                            inviteCode = raw.filter { it.isLetterOrDigit() }.uppercase().take(8)
                        },
                        label = { Text("家庭 8 位邀请码（无需输入横杠）") },
                        placeholder = { Text("直接输 8 位字母数字，如 XUUYTBU9") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    Spacer(Modifier.height(12.dp))
                    OutlinedTextField(
                        value = displayName,
                        onValueChange = { displayName = it },
                        label = { Text("你的称呼（可选，如 爸 / 妈 / 小明）") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )

                    Spacer(Modifier.height(8.dp))
                    TextButton(onClick = { showMtls = !showMtls }) {
                        Text(if (showMtls) "收起 mTLS 双向证书设置" else "高级选项：导入 mTLS 客户端证书 (.p12)")
                    }

                    if (showMtls) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            OutlinedButton(onClick = { p12Picker.launch(arrayOf("*/*")) }) {
                                Text(if (p12Base64.isBlank()) "选择 .p12 证书" else "重新选择")
                            }
                            Text(
                                text = if (p12FileName.isBlank()) "未选择" else "已载入：$p12FileName",
                                style = MaterialTheme.typography.bodySmall
                            )
                        }
                        Spacer(Modifier.height(8.dp))
                        OutlinedTextField(
                            value = p12Password,
                            onValueChange = { p12Password = it },
                            label = { Text("证书密码（若无密码留空）") },
                            visualTransformation = PasswordVisualTransformation(),
                            singleLine = true,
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

                    Spacer(Modifier.height(18.dp))
                    Button(
                        onClick = {
                            onConnect(serverUrl, inviteCode, displayName, p12Base64, p12Password)
                        },
                        enabled = !isBusy && serverUrl.isNotBlank() && inviteCode.isNotBlank(),
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(48.dp)
                    ) {
                        if (isBusy) {
                            CircularProgressIndicator(
                                strokeWidth = 2.dp,
                                color = MaterialTheme.colorScheme.onPrimary,
                                modifier = Modifier.height(20.dp)
                            )
                        } else {
                            Text("绑定并进入家庭空间")
                        }
                    }
                }
            }
        }
    }
}
