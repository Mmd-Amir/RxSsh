package app.rxssh.core

import android.content.Context
import android.os.Build
import android.security.KeyPairGeneratorSpec
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.math.BigInteger
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.SecureRandom
import java.util.Calendar
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import javax.security.auth.x500.X500Principal

/**
 * The 32-byte key that seals saved passwords and private keys in the core's
 * database. It is generated once and stored only wrapped by a key that lives
 * in the Android Keystore (hardware-backed on most devices), so it never sits
 * on disk in plain form.
 *
 *  - Android 6+ : AES-256-GCM key in AndroidKeyStore
 *  - Android 5.x: RSA key pair in AndroidKeyStore (the only type supported)
 */
object VaultKey {
    private const val PREFS = "vault"
    private const val PREF_WRAPPED = "wrapped"
    private const val ALIAS = "rxssh_vault_wrap"
    private const val STORE = "AndroidKeyStore"

    fun get(ctx: Context): ByteArray {
        val prefs = ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        prefs.getString(PREF_WRAPPED, null)?.let { stored ->
            try {
                return unwrap(stored)
            } catch (_: Exception) {
                // The keystore entry is gone (e.g. device restore); saved
                // secrets cannot be recovered, so start with a fresh key.
            }
        }
        val key = ByteArray(32).also { SecureRandom().nextBytes(it) }
        prefs.edit().putString(PREF_WRAPPED, wrap(ctx, key)).commit()
        return key
    }

    private fun keyStore(): KeyStore = KeyStore.getInstance(STORE).apply { load(null) }

    private fun wrap(ctx: Context, key: ByteArray): String {
        val ks = keyStore()
        if (ks.containsAlias(ALIAS)) ks.deleteEntry(ALIAS)
        return if (Build.VERSION.SDK_INT >= 23) {
            val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, STORE)
            gen.init(
                KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                    .setKeySize(256)
                    .build(),
            )
            val secret = gen.generateKey()
            val c = Cipher.getInstance("AES/GCM/NoPadding")
            c.init(Cipher.ENCRYPT_MODE, secret)
            "g:" + b64(c.iv) + ":" + b64(c.doFinal(key))
        } else {
            val start = Calendar.getInstance()
            val end = Calendar.getInstance().apply { add(Calendar.YEAR, 30) }
            @Suppress("DEPRECATION")
            val spec = KeyPairGeneratorSpec.Builder(ctx)
                .setAlias(ALIAS)
                .setSubject(X500Principal("CN=RX SSH"))
                .setSerialNumber(BigInteger.ONE)
                .setStartDate(start.time)
                .setEndDate(end.time)
                .build()
            val gen = KeyPairGenerator.getInstance("RSA", STORE)
            gen.initialize(spec)
            val pair = gen.generateKeyPair()
            val c = Cipher.getInstance("RSA/ECB/PKCS1Padding")
            c.init(Cipher.ENCRYPT_MODE, pair.public)
            "r:" + b64(c.doFinal(key))
        }
    }

    private fun unwrap(stored: String): ByteArray {
        val ks = keyStore()
        return when {
            stored.startsWith("g:") -> {
                val parts = stored.split(":")
                val secret = (ks.getEntry(ALIAS, null) as KeyStore.SecretKeyEntry).secretKey as SecretKey
                val c = Cipher.getInstance("AES/GCM/NoPadding")
                c.init(Cipher.DECRYPT_MODE, secret, GCMParameterSpec(128, unb64(parts[1])))
                c.doFinal(unb64(parts[2]))
            }
            stored.startsWith("r:") -> {
                val entry = ks.getEntry(ALIAS, null) as KeyStore.PrivateKeyEntry
                val c = Cipher.getInstance("RSA/ECB/PKCS1Padding")
                c.init(Cipher.DECRYPT_MODE, entry.privateKey)
                c.doFinal(unb64(stored.substring(2)))
            }
            else -> throw IllegalStateException("unknown key format")
        }.also { require(it.size == 32) { "bad vault key" } }
    }

    private fun b64(b: ByteArray) = Base64.encodeToString(b, Base64.NO_WRAP)
    private fun unb64(s: String) = Base64.decode(s, Base64.NO_WRAP)
}
