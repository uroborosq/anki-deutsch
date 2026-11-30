package io.github.uroborosq.ankideutsch.dict

import java.io.File
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.util.zip.GZIPInputStream

/**
 * Fetches the offline dictionary (an SQLite file built by cmd/wikt-import,
 * published gzipped as a GitHub release asset). It is too big to ship in the
 * APK; until it is installed, lookups go to live Wiktionary.
 */
object DictionaryDownloader {
    /**
     * A release of its own with a fixed tag, not "latest": app releases come
     * and go, and the tag carries the dictionary's schema version — a build
     * that reads another schema must point at another tag.
     */
    const val URL =
        "https://github.com/uroborosq/anki-deutsch/releases/download/dictionary-v1/de-compact.sqlite.gz"
    const val FILE_NAME = "de-compact.sqlite"

    private const val CONNECT_TIMEOUT_MS = 20_000
    private const val READ_TIMEOUT_MS = 30_000

    /**
     * Gunzips [source] into [target]. The data goes to "<target>.part" first
     * and is renamed only when complete, so a broken download never leaves a
     * truncated dictionary behind and an existing one stays usable.
     */
    fun install(source: InputStream, target: File, onProgress: (bytesWritten: Long) -> Unit = {}) {
        val part = File(target.path + ".part")

        try {
            var written = 0L

            GZIPInputStream(source).use { input ->
                part.outputStream().use { output ->
                    val buffer = ByteArray(64 * 1024)
                    while (true) {
                        val n = input.read(buffer)
                        if (n < 0) break

                        output.write(buffer, 0, n)
                        written += n
                        onProgress(written)
                    }
                }
            }

            if (written == 0L) throw IOException("the downloaded dictionary is empty")
            if (!part.renameTo(target)) throw IOException("cannot move the dictionary into place")
        } finally {
            part.delete()
        }
    }

    /** Opens the download; redirects (GitHub -> its CDN) are followed. */
    fun open(url: String = URL): InputStream {
        val connection = URL(url).openConnection() as HttpURLConnection
        connection.connectTimeout = CONNECT_TIMEOUT_MS
        connection.readTimeout = READ_TIMEOUT_MS
        connection.instanceFollowRedirects = true
        // The file is gzip itself; do not let the HTTP stack add another layer.
        connection.setRequestProperty("Accept-Encoding", "identity")

        val code = connection.responseCode
        if (code != HttpURLConnection.HTTP_OK) {
            connection.disconnect()
            throw IOException("HTTP $code")
        }

        return connection.inputStream
    }
}
