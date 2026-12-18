package io.github.shaxiaozhu.pigdesk

import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodChannel
import java.net.URL
import java.io.ByteArrayOutputStream
import javax.net.ssl.HttpsURLConnection

// Android's platform HTTP stack uses the active network and system proxy.
internal fun installUpdateNet(messenger: BinaryMessenger) {
    val queue = messenger.makeBackgroundTaskQueue()
    MethodChannel(messenger, "pigdesk/update", io.flutter.plugin.common.StandardMethodCodec.INSTANCE, queue)
        .setMethodCallHandler { call, result ->
            if (call.method == "proxy") {
                val proxy = runCatching {
                    val uri = java.net.URI("https://github.com/")
                    val first = java.net.ProxySelector.getDefault()?.select(uri)?.firstOrNull()
                    if (first?.type() == java.net.Proxy.Type.HTTP) {
                        val address = first.address() as java.net.InetSocketAddress
                        "PROXY " + address.hostString + ":" + address.port
                    } else null
                }.getOrNull()
                result.success(proxy)
                return@setMethodCallHandler
            }
            if (call.method != "releases") {
                result.notImplemented()
                return@setMethodCallHandler
            }
            val web = call.arguments == true
            val endpoint = if (web) "https://github.com/ShaXiaozhu/PigDesk/releases"
                else "https://api.github.com/repos/ShaXiaozhu/PigDesk/releases?per_page=10"
            var conn: HttpsURLConnection? = null
            try {
                val http = URL(endpoint).openConnection() as HttpsURLConnection
                conn = http
                http.connectTimeout = 4500
                http.readTimeout = 5500
                http.useCaches = false
                http.instanceFollowRedirects = false
                http.setRequestProperty("User-Agent", "PigDesk-Android")
                http.setRequestProperty("Accept", if (web) "text/html" else "application/vnd.github+json")
                val code = http.responseCode
                if (code != 200) {
                    result.error("HTTP", code.toString(), null)
                } else {
                    val bytes = ByteArrayOutputStream()
                    http.inputStream.use { input ->
                        val block = ByteArray(16384)
                        while (true) {
                            val n = input.read(block)
                            if (n < 0) break
                            require(bytes.size() + n <= 4194304)
                            bytes.write(block, 0, n)
                        }
                    }
                    result.success(bytes.toByteArray())
                }
            } catch (e: Exception) {
                result.error(e.javaClass.simpleName, null, null)
            } finally {
                conn?.disconnect()
            }
        }
}
