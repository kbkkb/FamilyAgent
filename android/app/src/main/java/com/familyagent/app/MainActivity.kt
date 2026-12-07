package com.familyagent.app

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.lifecycle.viewmodel.compose.viewModel
import com.familyagent.app.ui.ChatScreen
import com.familyagent.app.ui.ChatViewModel
import com.familyagent.app.ui.FamilyScreen
import com.familyagent.app.ui.PairingScreen
import com.familyagent.app.ui.SettingsScreen
import com.familyagent.app.ui.theme.FamilyAgentTheme
import com.familyagent.app.voice.VoiceCallScreen

private enum class AppPage {
    CHAT, FAMILY, SETTINGS, VOICE_CALL
}

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            FamilyAgentTheme {
                val vm: ChatViewModel = viewModel()
                val state by vm.state.collectAsState()
                var page by remember { mutableStateOf(AppPage.CHAT) }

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
                            onOpenFamily = { page = AppPage.FAMILY },
                            onOpenSettings = { page = AppPage.SETTINGS },
                            onOpenVoiceCall = { page = AppPage.VOICE_CALL }
                        )
                        AppPage.FAMILY -> FamilyScreen(
                            vm = vm,
                            onBack = { page = AppPage.CHAT }
                        )
                        AppPage.SETTINGS -> SettingsScreen(
                            vm = vm,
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
}
