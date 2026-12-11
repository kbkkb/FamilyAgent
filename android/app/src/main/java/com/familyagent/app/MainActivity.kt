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
import com.familyagent.app.ui.theme.FamilyAgentTheme
import com.familyagent.app.voice.VoiceCallScreen

private enum class AppPage {
    CHAT, BUS, FAMILY, MEMBERS, SETTINGS, VOICE_CALL
}

private data class IncomingSharePayload(
    val text: String?,
    val streamUri: Uri?,
    val mimeType: String?,
    val ts: Long = System.currentTimeMillis()
)

class MainActivity : ComponentActivity() {
    private var pendingShare by mutableStateOf<IncomingSharePayload?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        captureShareIntent(intent)

        setContent {
            FamilyAgentTheme {
                val vm: ChatViewModel = viewModel()
                val state by vm.state.collectAsState()
                var page by remember { mutableStateOf(AppPage.CHAT) }

                LaunchedEffect(state.session.isPaired) {
                    if (state.session.isPaired) {
                        TripReminderWorker.schedule(applicationContext)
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
                    PairingScreen(
                        isBusy = state.isPairingBusy,
                        errorText = state.pairingError,
                        onConnect = { url, code, name, p12, pass ->
                            vm.pairWithServer(url, code, name, p12, pass)
                        }
                    )
                } else {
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
                            onBack = { page = AppPage.CHAT }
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
        captureShareIntent(intent)
    }

    private fun captureShareIntent(intent: Intent?) {
        if (intent == null || intent.action != Intent.ACTION_SEND) return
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
