package io.github.uroborosq.ankideutsch.dict

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.IOException
import java.io.InputStream
import java.io.SequenceInputStream
import java.util.zip.GZIPOutputStream

class DictionaryDownloaderTest {
    @get:Rule
    val tmp = TemporaryFolder()

    private val content = "{\"w\":\"Obst\"}\n".toByteArray()

    private fun gzip(bytes: ByteArray): ByteArray {
        val out = ByteArrayOutputStream()
        GZIPOutputStream(out).use { it.write(bytes) }
        return out.toByteArray()
    }

    private fun target() = File(tmp.root, "dict.sqlite")

    private fun part() = File(tmp.root, "dict.sqlite.part")

    @Test
    fun `the download comes from the dictionary-v2 release`() {
        assertTrue(DictionaryDownloader.URL.endsWith("/dictionary-v2/de-compact.sqlite.gz"))
    }

    @Test
    fun `install gunzips into the target`() {
        DictionaryDownloader.install(ByteArrayInputStream(gzip(content)), target())

        assertArrayEquals(content, target().readBytes())
        assertFalse(part().exists())
    }

    @Test
    fun `install reports progress`() {
        val progress = mutableListOf<Long>()

        DictionaryDownloader.install(ByteArrayInputStream(gzip(content)), target()) { progress += it }

        assertEquals(content.size.toLong(), progress.last())
    }

    @Test
    fun `install replaces an existing target`() {
        target().writeText("old")

        DictionaryDownloader.install(ByteArrayInputStream(gzip(content)), target())

        assertArrayEquals(content, target().readBytes())
    }

    @Test
    fun `install leaves no file when the body is not gzip`() {
        assertThrows(IOException::class.java) {
            DictionaryDownloader.install(ByteArrayInputStream("<html>404</html>".toByteArray()), target())
        }

        assertFalse(target().exists())
        assertFalse(part().exists())
    }

    @Test
    fun `install keeps the old target when the stream breaks`() {
        target().writeText("old")
        val gz = gzip(ByteArray(200_000) { (it * 31).toByte() })
        val broken = SequenceInputStream(
            ByteArrayInputStream(gz, 0, gz.size / 2),
            object : InputStream() {
                override fun read(): Int = throw IOException("connection reset")
            },
        )

        assertThrows(IOException::class.java) { DictionaryDownloader.install(broken, target()) }

        assertEquals("old", target().readText())
        assertFalse(part().exists())
    }

    @Test
    fun `install rejects an empty dictionary`() {
        assertThrows(IOException::class.java) {
            DictionaryDownloader.install(ByteArrayInputStream(gzip(ByteArray(0))), target())
        }

        assertFalse(target().exists())
    }
}
