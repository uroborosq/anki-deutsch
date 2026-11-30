package io.github.uroborosq.ankideutsch.core

import ankideutsch.mobile.App
import ankideutsch.mobile.Bridge
import ankideutsch.mobile.Mobile
import ankideutsch.mobile.Note
import ankideutsch.mobile.Scan
import io.github.uroborosq.ankideutsch.anki.AnkiDroidBridge

/**
 * [Core] on the gomobile-bound Go library (package `mobile` in the repo root).
 * A plain field-for-field mapping: it cannot run without the native library,
 * so it holds no logic worth a unit test.
 *
 * [dictPath] is the offline SQLite dictionary; when the file does not exist
 * the Go side falls back to live Wiktionary.
 */
class GoCore(bridge: AnkiDroidBridge, dictPath: String) : Core {
    private val app: App = Mobile.newApp(GoBridge(bridge), dictPath)

    override val offline: Boolean = app.offline()

    override fun decks(): List<String> {
        val list = app.decks()
        return List(list.len().toInt()) { list.get(it.toLong()) }
    }

    override fun preview(lemma: String): Card? =
        app.preview(lemma)?.let { Card(front = it.front, back = it.back, tags = it.tags) }

    override fun add(deck: String, card: Card): Long {
        val note = Note()
        note.front = card.front
        note.back = card.back
        note.tags = card.tags

        return app.add(deck, note)
    }

    override fun scan(deck: String): ScanSession = GoScan(app, app.scan(deck))

    override fun close() = app.close()

    private class GoScan(private val app: App, private val scan: Scan) : ScanSession {
        override val items: List<ScanItem> = List(scan.len().toInt()) { i ->
            val s = scan.get(i.toLong())
            ScanItem(lemma = s.lemma, preview = s.preview, skipped = s.skipped, reason = s.reason)
        }

        override fun apply(selected: Set<Int>): ApplyOutcome {
            // The Go side applies whatever is marked Selected on its own objects.
            for (i in items.indices) {
                scan.get(i.toLong()).selected = i in selected
            }

            val result = app.apply(scan)
            return ApplyOutcome(updated = result.updated.toInt(), failed = result.failed.toInt())
        }
    }

    /** The Go-visible face of [AnkiDroidBridge]; exceptions become Go errors. */
    private class GoBridge(private val bridge: AnkiDroidBridge) : Bridge {
        override fun deckNames(): String = bridge.deckNames()

        override fun addNote(deck: String, front: String, back: String, tags: String): Long =
            bridge.addNote(deck, front, back, tags)

        override fun findNotes(deck: String): String = bridge.findNotes(deck)

        override fun updateField(noteID: Long, field: String, value: String) =
            bridge.updateField(noteID, field, value)
    }
}
