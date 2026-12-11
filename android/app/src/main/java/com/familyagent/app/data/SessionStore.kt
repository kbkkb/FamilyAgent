package com.familyagent.app.data

import android.content.Context
import android.os.Build
import android.provider.Settings
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import java.security.MessageDigest
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

data class AuthSession(
    val serverUrl: String,
    val accessToken: String,
    val refreshToken: String,
    val deviceId: String,
    val userId: String,
    val displayName: String,
    val role: String,
    val canInvite: Boolean = false,
    val canEditFamily: Boolean = true,
    val mtlsP12Base64: String = "",
    val mtlsP12Password: String = ""
) {
    val isPaired: Boolean
        get() = serverUrl.isNotBlank() && accessToken.isNotBlank() && deviceId.isNotBlank()

    val hasMtlsCert: Boolean
        get() = mtlsP12Base64.isNotBlank()

    val isAdmin: Boolean
        get() = role == "admin"

    val effectiveCanInvite: Boolean
        get() = isAdmin || canInvite
}

data class UserPreferences(
    val fontScale: Float = 1.0f,         // 1.0f (标准) | 1.15f (偏大) | 1.3f (超大)
    val autoReadReply: Boolean = false,  // Auto TTS after assistant finishes
    val ttsSpeechRate: Float = 1.0f,     // 0.7f .. 1.5f
    val vadPauseMs: Long = 1400L,        // 1000L | 1400L | 2000L
    val vadThreshold: Double = 950.0,    // 650.0 (高灵敏) | 950.0 (中) | 1400.0 (低)
    val careMode: Boolean = false        // Elder-friendly large-font voice-first home mode
)

class SessionStore(private val context: Context) {
    private val prefs = context.getSharedPreferences("fa_secure_store", Context.MODE_PRIVATE)
    private val keyAlias = "familyagent_aes_master_v1"

    fun load(): AuthSession {
        return AuthSession(
            serverUrl = prefs.getString("server_url", "") ?: "",
            accessToken = decrypt(prefs.getString("enc_access_token", "") ?: ""),
            refreshToken = decrypt(prefs.getString("enc_refresh_token", "") ?: ""),
            deviceId = prefs.getString("device_id", "") ?: "",
            userId = prefs.getString("user_id", "") ?: "",
            displayName = prefs.getString("display_name", "") ?: "",
            role = prefs.getString("role", "member") ?: "member",
            canInvite = prefs.getBoolean("can_invite", false),
            canEditFamily = prefs.getBoolean("can_edit_family", true),
            mtlsP12Base64 = decrypt(prefs.getString("enc_p12_b64", "") ?: ""),
            mtlsP12Password = decrypt(prefs.getString("enc_p12_pass", "") ?: "")
        )
    }

    fun save(session: AuthSession) {
        prefs.edit()
            .putString("server_url", session.serverUrl.trim().trimEnd('/'))
            .putString("enc_access_token", encrypt(session.accessToken))
            .putString("enc_refresh_token", encrypt(session.refreshToken))
            .putString("device_id", session.deviceId)
            .putString("user_id", session.userId)
            .putString("display_name", session.displayName)
            .putString("role", session.role)
            .putBoolean("can_invite", session.canInvite)
            .putBoolean("can_edit_family", session.canEditFamily)
            .putString("enc_p12_b64", encrypt(session.mtlsP12Base64))
            .putString("enc_p12_pass", encrypt(session.mtlsP12Password))
            .apply()
    }

    fun updateTokens(accessToken: String, refreshToken: String) {
        prefs.edit()
            .putString("enc_access_token", encrypt(accessToken))
            .putString("enc_refresh_token", encrypt(refreshToken))
            .apply()
    }

    fun updateDisplayName(name: String) {
        prefs.edit().putString("display_name", name.trim()).apply()
    }

    fun updatePermissions(role: String, canInvite: Boolean, canEditFamily: Boolean) {
        prefs.edit()
            .putString("role", role)
            .putBoolean("can_invite", canInvite)
            .putBoolean("can_edit_family", canEditFamily)
            .apply()
    }

    fun loadPrefs(): UserPreferences {
        return UserPreferences(
            fontScale = prefs.getFloat("pref_font_scale", 1.0f),
            autoReadReply = prefs.getBoolean("pref_auto_read", false),
            ttsSpeechRate = prefs.getFloat("pref_tts_rate", 1.0f),
            vadPauseMs = prefs.getLong("pref_vad_pause_ms", 1400L),
            vadThreshold = prefs.getFloat("pref_vad_threshold", 950f).toDouble(),
            careMode = prefs.getBoolean("pref_care_mode", false)
        )
    }

    fun savePrefs(p: UserPreferences) {
        prefs.edit()
            .putFloat("pref_font_scale", p.fontScale)
            .putBoolean("pref_auto_read", p.autoReadReply)
            .putFloat("pref_tts_rate", p.ttsSpeechRate)
            .putLong("pref_vad_pause_ms", p.vadPauseMs)
            .putFloat("pref_vad_threshold", p.vadThreshold.toFloat())
            .putBoolean("pref_care_mode", p.careMode)
            .apply()
    }

    fun clearSession() {
        // Only clear authentication credentials & member identity; preserve last server_url,
        // Care Mode / font / voice preferences, and region_mode for effortless re-login.
        prefs.edit()
            .remove("enc_access_token")
            .remove("enc_refresh_token")
            .remove("device_id")
            .remove("user_id")
            .remove("display_name")
            .remove("role")
            .remove("can_invite")
            .remove("can_edit_family")
            .remove("enc_p12_b64")
            .remove("enc_p12_pass")
            .apply()
    }

    fun getRegionMode(): String = prefs.getString("region_mode", "AUTO") ?: "AUTO"
    fun setRegionMode(mode: String) {
        prefs.edit().putString("region_mode", mode).apply()
    }

    fun deviceName(): String = "${Build.MANUFACTURER} ${Build.MODEL}".trim()

    fun deviceFingerprint(): String {
        val raw = Settings.Secure.getString(context.contentResolver, Settings.Secure.ANDROID_ID)
            ?: "${Build.BOARD}-${Build.MODEL}"
        val digest = MessageDigest.getInstance("SHA-256").digest(raw.toByteArray())
        return digest.joinToString("") { "%02x".format(it) }.take(24)
    }

    private fun getOrCreateKey(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        val existing = ks.getKey(keyAlias, null) as? SecretKey
        if (existing != null) return existing
        val spec = KeyGenParameterSpec.Builder(
            keyAlias,
            KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT
        )
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256)
            .build()
        val kg = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        kg.init(spec)
        return kg.generateKey()
    }

    private fun encrypt(plain: String): String {
        if (plain.isEmpty()) return ""
        return try {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.ENCRYPT_MODE, getOrCreateKey())
            val iv = cipher.iv
            val enc = cipher.doFinal(plain.toByteArray(Charsets.UTF_8))
            val combined = ByteArray(iv.size + enc.size)
            System.arraycopy(iv, 0, combined, 0, iv.size)
            System.arraycopy(enc, 0, combined, iv.size, enc.size)
            Base64.encodeToString(combined, Base64.NO_WRAP)
        } catch (_: Exception) {
            ""
        }
    }

    private fun decrypt(encoded: String): String {
        if (encoded.isEmpty()) return ""
        return try {
            val combined = Base64.decode(encoded, Base64.NO_WRAP)
            if (combined.size <= 12) return ""
            val iv = combined.copyOfRange(0, 12)
            val ciphertext = combined.copyOfRange(12, combined.size)
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, getOrCreateKey(), GCMParameterSpec(128, iv))
            String(cipher.doFinal(ciphertext), Charsets.UTF_8)
        } catch (_: Exception) {
            ""
        }
    }
}
