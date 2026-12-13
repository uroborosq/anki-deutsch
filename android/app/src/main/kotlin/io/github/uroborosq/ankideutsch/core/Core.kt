package io.github.uroborosq.ankideutsch.core

/**
 * A card as shown to and edited by the user. [translation] is the question of
 * the reverse (Russian to German) card; when it is empty the note gets no
 * reverse card. [tags] is space-separated.
 */
data class Card(val front: String, val back: String, val translation: String, val tags: String)

/**
 * One card a looked-up word can produce (der See / die See). [preselected]
 * ones start ticked; [properName] marks a name rather than a common word.
 */
data class Variant(val card: Card, val preselected: Boolean, val properName: Boolean)

/**
 * A suggested spelling for a partly typed word, with a short translation.
 * [lemma] and [gloss] are shown; [text] is what the word field becomes when
 * the row is picked: the typed article or "sich", then the lemma ("der See").
 */
data class Completion(val lemma: String, val gloss: String, val text: String = lemma)

/**
 * A proposed enrichment of one incomplete note. Skipped ones cannot be applied.
 * [ambiguous] (more than one choice) items wait for the user; [choice] is the index shown, and [front]
 * and [preview] belong to it.
 */
data class ScanItem(
    val lemma: String,
    val front: String,
    val preview: String,
    val skipped: Boolean,
    val reason: String,
    val choiceCount: Int,
    val choice: Int,
) {
    /** The user has more than one choice to pick from (a skipped item has none). */
    val ambiguous: Boolean get() = !skipped && choiceCount > 1
}

data class ApplyOutcome(val updated: Int, val failed: Int)

/** The result of scanning a deck; [apply] writes the chosen suggestions back. */
interface ScanSession {
    val items: List<ScanItem>

    /** Switches item [index] to its next choice (wrapping) and returns the updated item. */
    fun nextChoice(index: Int): ScanItem

    /** [selected] holds indices into [items]; skipped items are ignored. Each writes its current choice. */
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

    /** Every card the word would produce; empty when the dictionary has no entry. */
    fun preview(lemma: String): List<Variant>

    /** Suggestions for a partly typed word; empty when there are none or lookups are online. */
    fun complete(text: String): List<Completion>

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
