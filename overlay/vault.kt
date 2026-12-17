package com.carriez.flutter_hbb

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodChannel
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

// Per-pair secrets with one optional startup target. No export or plaintext password on disk.
internal fun installPigVault(ctx: Context, messenger: BinaryMessenger) {
    val prefs = ctx.getSharedPreferences("pigdesk-connection", Context.MODE_PRIVATE)
    val alias = "pigdesk.pair.v1"
    MethodChannel(messenger, "pigdesk/pair").setMethodCallHandler { call, result ->
        try {
            val pair = call.argument<String>("pair") ?: ""
            val isCurrent = pair.isNotEmpty() && pair == prefs.getString("pair", "")
            val dataKey = "cipher." + pair
            val ivKey = "iv." + pair
            when (call.method) {
                "resume" -> result.success(if (prefs.getBoolean("auto", false)) prefs.getString("pair", "") else "")
                "forget" -> {
                    if (pair.isNotEmpty()) {
                        val editor = prefs.edit().remove(dataKey).remove(ivKey)
                        if (isCurrent) editor.remove("pair").remove("auto")
                        check(editor.commit())
                        result.success(true)
                        return@setMethodCallHandler
                    }
                    check(prefs.edit().clear().commit())
                    KeyStore.getInstance("AndroidKeyStore").apply { load(null); deleteEntry(alias) }
                    result.success(true)
                }
                "save" -> {
                    require(pair == "pigdesk-release-v1" || pair.matches(Regex("[A-Za-z0-9_-]{1,128}:[A-Za-z0-9_-]{1,128}")))
                    val value = call.argument<String>("secret") ?: ""
                    val edit = prefs.edit().remove(dataKey).remove(ivKey)
                    if (call.argument<Boolean>("auto") == true) edit.putString("pair",pair).putBoolean("auto",true)
                    else if (isCurrent) edit.remove("pair").remove("auto")
                    if (value.isNotEmpty()) {
                        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
                        val key = ks.getKey(alias,null) as? SecretKey ?: KeyGenerator.getInstance(
                            KeyProperties.KEY_ALGORITHM_AES,"AndroidKeyStore").run {
                            init(KeyGenParameterSpec.Builder(alias,KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build())
                            generateKey()
                        }
                        val c = Cipher.getInstance("AES/GCM/NoPadding")
                        c.init(Cipher.ENCRYPT_MODE,key)
                        c.updateAAD(pair.toByteArray())
                        edit.putString(ivKey,Base64.encodeToString(c.iv,Base64.NO_WRAP))
                        edit.putString(dataKey,Base64.encodeToString(c.doFinal(value.toByteArray()),Base64.NO_WRAP))
                    }
                    check(edit.commit())
                    result.success(true)
                }
                "read" -> {
                    if (pair.isEmpty() || !prefs.contains(dataKey)) result.success(null)
                    else {
                        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
                        val c = Cipher.getInstance("AES/GCM/NoPadding")
                        val iv = Base64.decode(prefs.getString(ivKey,"")!!,Base64.NO_WRAP)
                        c.init(Cipher.DECRYPT_MODE,ks.getKey(alias,null),GCMParameterSpec(128,iv))
                        c.updateAAD(pair.toByteArray())
                        result.success(String(c.doFinal(Base64.decode(prefs.getString(dataKey,"")!!,Base64.NO_WRAP)),Charsets.UTF_8))
                    }
                }
                else -> result.notImplemented()
            }
        } catch (_: Exception) { result.error("vault","无法访问本机密钥库",null) }
    }
}
