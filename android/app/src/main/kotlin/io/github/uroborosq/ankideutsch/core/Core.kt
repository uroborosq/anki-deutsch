package io.github.uroborosq.ankideutsch.core

/** A card as shown to and edited by the user. [tags] is space-separated. */
data class Card(val front: String, val back: String, val tags: String)

/** A proposed enrichment of one incomplete note. Skipped ones cannot be applied. */
data class ScanItem(val lemma: String, val preview: String, val skipped: Boolean, val reason: String)

data class ApplyOutcome(val updated: Int, val failed: Int)

/** The result of scanning a deck; [apply] writes the chosen suggestions back. */
interface ScanSession {
    val items: List<ScanItem>

    /** [selected] holds indices into [items]; skipped items are ignored. */
    fun apply(selected: Set<Int>): ApplyOutcome
}

/**
 * The use cases the UI drives (the Go core behind an interface, so the view
 * model can be tested without the native library). Every call blocks on
 * network or AnkiDroid I/O and may throw: never call it on the main thread.
 */
interface Core {
    /** Whether lookups use the offline dictionary rather than live Wiktionary. */
    val offline: Boolean

    fun decks(): List<String>

    /** The card a word would produce, or null when the dictionary has no entry. */
    fun preview(lemma: String): Card?

    /** Stores the card in [deck] and returns the new note id. */
    fun add(deck: String, card: Card): Long

    fun scan(deck: String): ScanSession

    /**
     * Releases what the Core holds open (the dictionary file). Whoever builds
     * a Core owns it and must close it when replacing or abandoning it; it
     * must not be used afterwards.
     */
    fun close()
}
