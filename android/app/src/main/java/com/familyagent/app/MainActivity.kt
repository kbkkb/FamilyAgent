package com.familyagent.app

import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.lifecycle.viewmodel.compose.viewModel
import com.familyagent.app.tools.TripReminderWorker
import com.familyagent.app.ui.BusScreen
import com.familyagent.app.ui.ChatScreen
import com.familyagent.app.ui.ChatViewModel
import com.familyagent.app.ui.FamilyScreen
import com.familyagent.app.ui.MemberAdminScreen
import com.familyagent.app.ui.PairingScreen
import com.familyagent.app.ui.SettingsScreen
import com.familyagent.app.ui.UsageScreen
import com.familyagent.app.ui.theme.FamilyAgentTheme
import com.familyagent.app.voice.VoiceCallScreen

private enum class AppPage {
    CHAT, BUS, FAMILY, MEMBERS, SETTINGS, USAGE, VOICE_CALL
}

private data class IncomingSharePayload(
    val text: String?,
    val streamUri: Uri?,
    val mimeType: String?,
    val ts: Long = System.currentTimeMillis()
)

private data class IncomingPairPayload(
    val serverUrl: String,
    val inviteCode: String,
    val displayName: String,
    val ts: Long = System.currentTimeMillis()
)

class MainActivity : ComponentActivity() {
    private var pendingShare by mutableStateOf<IncomingSharePayload?>(null)
    private var pendingPair by mutableStateOf<IncomingPairPayload?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        captureIncomingIntent(intent)

        setContent {
            FamilyAgentTheme {
                val vm: ChatViewModel = viewModel()
                val state by vm.state.collectAsState()
                var page by remember { mutableStateOf(AppPage.CHAT) }

                LaunchedEffect(state.session.isPaired) {
                    if (state.session.isPaired) {
                        TripReminderWorker.schedule(applicationContext)
                    } else {
                        page = AppPage.CHAT
                    }
                }

                val share = pendingShare
                LaunchedEffect(share, state.session.isPaired) {
                    if (share != null && state.session.isPaired) {
                        vm.handleIncomingShare(share.text, share.streamUri, share.mimeType)
                        page = AppPage.CHAT
                        pendingShare = null
                    }
                }

                if (!state.session.isPaired) {
                    val pairLink = pendingPair
                    PairingScreen(
                        isBusy = state.isPairingBusy,
                        errorText = state.pairingError,
                        prefillServerUrl = pairLink?.serverUrl?.ifBlank { state.session.serverUrl } ?: state.session.serverUrl,
                        prefillInviteCode = pairLink?.inviteCode.orEmpty(),
                        prefillDisplayName = pairLink?.displayName.orEmpty(),
                        prefillSeq = pairLink?.ts ?: 0L,
                        onConnect = { url, code, name, p12, pass ->
                            vm.pairWithServer(url, code, name, p12, pass)
                        }
                    )
                } else {
                    LaunchedEffect(Unit) { pendingPair = null }
                    when (page) {
                        AppPage.CHAT -> ChatScreen(
                            vm = vm,
                            onOpenBus = { page = AppPage.BUS },
                            onOpenFamily = { page = AppPage.FAMILY },
                            onOpenMembers = { page = AppPage.MEMBERS },
                            onOpenSettings = { page = AppPage.SETTINGS },
                            onOpenVoiceCall = { page = AppPage.VOICE_CALL }
                        )
                        AppPage.BUS -> BusScreen(
                            fontScale = state.prefs.fontScale,
                            onBack = { page = AppPage.CHAT },
                            onAskAi = { prompt ->
                                page = AppPage.CHAT
                                vm.sendMessage(prompt)
                            }
                        )
                        AppPage.FAMILY -> FamilyScreen(
                            vm = vm,
                            onBack = { page = AppPage.CHAT }
                        )
                        AppPage.MEMBERS -> MemberAdminScreen(
                            vm = vm,
                            onBack = { page = AppPage.CHAT }
                        )
                        AppPage.SETTINGS -> SettingsScreen(
                            vm = vm,
                            onOpenMembers = { page = AppPage.MEMBERS },
                            onOpenUsage = { page = AppPage.USAGE },
                            onBack = { page = AppPage.CHAT }
                        )
                        AppPage.USAGE -> UsageScreen(
                            vm = vm,
                            onBack = { page = AppPage.SETTINGS }
                        )
                        AppPage.VOICE_CALL -> VoiceCallScreen(
                            vm = vm,
                            onHangUp = { page = AppPage.CHAT }
                        )
                    }
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        captureIncomingIntent(intent)
    }

    private fun captureIncomingIntent(intent: Intent?) {
        if (intent == null) return
        if (intent.action == Intent.ACTION_VIEW) {
            val data = intent.data
            if (data != null && data.scheme.equals("familyagent", ignoreCase = true) && data.host.equals("pair", ignoreCase = true)) {
                val srv = data.getQueryParameter("server").orEmpty().trim()
                val code = data.getQueryParameter("code").orEmpty().filter { it.isLetterOrDigit() }.uppercase().take(8)
                val name = data.getQueryParameter("name").orEmpty().trim()
                if (srv.isNotBlank() || code.isNotBlank()) {
                    pendingPair = IncomingPairPayload(serverUrl = srv, inviteCode = code, displayName = name)
                }
                return
            }
        }
        if (intent.action != Intent.ACTION_SEND) return
        val mime = intent.type
        val text = intent.getStringExtra(Intent.EXTRA_TEXT)
            ?: intent.getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString()
        val uri: Uri? = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            intent.getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java)
        } else {
            @Suppress("DEPRECATION")
            intent.getParcelableExtra(Intent.EXTRA_STREAM)
        }
        if (!text.isNullOrBlank() || uri != null) {
            pendingShare = IncomingSharePayload(text = text, streamUri = uri, mimeType = mime)
        }
    }
}
