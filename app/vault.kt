package io.github.shaxiaozhu.pigdesk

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
    var player: android.media.AudioTrack? = null
    MethodChannel(messenger,"pigdesk/sound").setMethodCallHandler { call,result ->
        try {
            if(call.method=="stop"){
                player?.release()
                player=null
                result.success(true)
            }else if(call.method=="write"){
                val pcm=call.arguments as ByteArray
                require(pcm.size in 2..9600 && pcm.size%2==0)
                if(player==null){
                    val min=android.media.AudioTrack.getMinBufferSize(24000,4,2)
                    require(min>0)
                    val track=android.media.AudioTrack.Builder()
                        .setAudioFormat(android.media.AudioFormat.Builder().setEncoding(android.media.AudioFormat.ENCODING_PCM_16BIT)
                            .setSampleRate(24000).setChannelMask(android.media.AudioFormat.CHANNEL_OUT_MONO).build())
                        .setBufferSizeInBytes(maxOf(9600,min)).build()
                    player=track
                    track.play()
                }
                result.success(player!!.write(pcm,0,pcm.size,android.media.AudioTrack.WRITE_NON_BLOCKING)>=0)
            }else result.notImplemented()
        }catch(e:Exception){player?.release();player=null;result.success(false)}
    }
    val prefs = ctx.getSharedPreferences("pigdesk-connection", Context.MODE_PRIVATE)
    val alias = "pigdesk.pair.v1"
    MethodChannel(messenger, "pigdesk/pair").setMethodCallHandler { call, result ->
        try {
            val pair = call.argument<String>("pair") ?: ""
            val isCurrent = pair.isNotEmpty() && pair == prefs.getString("pair", "")
            val dataKey = "cipher." + pair
            val ivKey = "iv." + pair
            when (call.method) {
                "localApk" -> result.success(ctx.applicationInfo.sourceDir)
                "install" -> result.success(installUpdate(ctx, requireNotNull(call.argument<String>("path"))))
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
        } catch (_: Exception) { result.error("vault","Secure storage unavailable",null) }
    }
}

class PigUpdateProvider : androidx.core.content.FileProvider()

@Suppress("DEPRECATION")
private fun installUpdate(ctx: Context, path: String): Boolean {
    val file = java.io.File(path).canonicalFile
    require(file.parentFile == java.io.File(ctx.cacheDir, "pig-updates").canonicalFile && file.isFile)
    val pm = ctx.packageManager
    val flags = android.content.pm.PackageManager.GET_SIGNATURES
    val current = pm.getPackageInfo(ctx.packageName, flags)
    val next = requireNotNull(pm.getPackageArchiveInfo(file.path, flags))
    require(next.packageName == ctx.packageName && next.versionCode > current.versionCode)
    val trusted = requireNotNull(current.signatures).single()
    require(requireNotNull(next.signatures).single() == trusted)
    if (android.os.Build.VERSION.SDK_INT >= 26 && !pm.canRequestPackageInstalls()) {
        ctx.startActivity(android.content.Intent(android.provider.Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
            android.net.Uri.parse("package:" + ctx.packageName)).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
        return false
    }
    val uri = androidx.core.content.FileProvider.getUriForFile(ctx, ctx.packageName + ".pigupdates", file)
    ctx.startActivity(android.content.Intent(android.content.Intent.ACTION_VIEW)
        .setDataAndType(uri, "application/vnd.android.package-archive")
        .addFlags(android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION or android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
    return true
}
