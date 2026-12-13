package io.github.uroborosq.ankideutsch.anki

/** A note as AnkiDroid stores it: field values in the order of its note type. */
data class NoteRow(val id: Long, val modelId: Long, val fields: List<String>, val tags: List<String>)

/**
 * The AnkiDroid operations the bridge needs. The real implementation
 * ([ContentProviderStore]) talks to AnkiDroid's ContentProvider; tests use a
 * fake. Every method may throw (e.g. SecurityException when the permission was
 * revoked, IllegalStateException when AnkiDroid does not answer).
 */
interface AnkiStore {
    /** Deck id -> full deck name ("Parent::Child"). */
    fun decks(): Map<Long, String>

    /** Note type id -> name. */
    fun models(): Map<Long, String>

    /** Field names of a note type, or null when it does not exist. */
    fun fieldNames(modelId: Long): List<String>?

    /** Creates a note type with the fields, cards and styling of [spec]; returns its id. */
    fun addModel(spec: NoteTypeSpec): Long

    /** Whether a note of this type already has [firstField] as its first field. */
    fun hasDuplicate(modelId: Long, firstField: String): Boolean

    fun addNote(modelId: Long, deckId: Long, fields: List<String>, tags: List<String>): Long

    /** Notes matching an Anki browser search string. */
    fun findNotes(search: String): List<NoteRow>

    fun note(id: Long): NoteRow?

    /** Replaces all field values of a note. */
    fun updateFields(id: Long, fields: List<String>)
}
