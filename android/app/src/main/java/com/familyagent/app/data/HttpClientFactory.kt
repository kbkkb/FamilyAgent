package com.familyagent.app.data

import android.util.Base64
import okhttp3.OkHttpClient
import java.io.ByteArrayInputStream
import java.security.KeyStore
import java.security.SecureRandom
import java.util.concurrent.TimeUnit
import javax.net.ssl.KeyManagerFactory
import javax.net.ssl.SSLContext
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager

object HttpClientFactory {

    /**
     * Builds an OkHttpClient that enforces system TLS verification and optionally mounts
     * a user-imported PKCS#12 (.p12) client certificate for mTLS.
     */
    fun build(
        p12Base64: String = "",
        p12Password: String = "",
        streaming: Boolean = false
    ): OkHttpClient {
        val builder = OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            .writeTimeout(60, TimeUnit.SECONDS)
            .readTimeout(if (streaming) 0 else 30, TimeUnit.SECONDS)

        if (p12Base64.isNotBlank()) {
            val p12Bytes = Base64.decode(p12Base64, Base64.DEFAULT)
            val passwordChars = p12Password.toCharArray()

            val clientKeyStore = KeyStore.getInstance("PKCS12").apply {
                load(ByteArrayInputStream(p12Bytes), passwordChars)
            }
            val kmf = KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm()).apply {
                init(clientKeyStore, passwordChars)
            }

            val tmf = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm()).apply {
                init(null as KeyStore?)
            }
            val x509Trust = tmf.trustManagers.filterIsInstance<X509TrustManager>().first()

            val sslContext = SSLContext.getInstance("TLS").apply {
                init(kmf.keyManagers, arrayOf(x509Trust), SecureRandom())
            }
            builder.sslSocketFactory(sslContext.socketFactory, x509Trust)
        }

        return builder.build()
    }
}
