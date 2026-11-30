package io.github.uroborosq.ankideutsch.anki

/** A failure the user can act on; its message is shown as is. */
class BridgeException(message: String) : Exception(message)

/**
 * The card storage the Go core calls into (same method set as the gomobile
 * interface ankideutsch.mobile.Bridge; GoCore adapts it). All decisions about
 * decks, note types and field positions live here, on top of an [AnkiStore].
 *
 * Called from Go threads, possibly concurrently, hence the synchronized cache.
 */
class AnkiDroidBridge(private val store: AnkiStore) {
    private val lock = Any()
    private var noteModel: Model? = null

    private class Model(val id: Long, val fieldNames: List<String>)

    /** All deck names as a JSON array, sorted for display. */
    fun deckNames(): String =
        encodeStrings(store.decks().values.sortedWith(String.CASE_INSENSITIVE_ORDER))

    /** Creates a Front/Back note in [deck]; [tags] is space-separated. */
    fun addNote(deck: String, front: String, back: String, tags: String): Long {
        val deckId = store.decks().entries.firstOrNull { it.value == deck }?.key
            ?: throw BridgeException("deck \"$deck\" not found in AnkiDroid")

        val model = noteModel()
        val fields = placeFields(model.fieldNames, front, back)
            ?: throw BridgeException("note type ${model.id} has no Front and Back fields")

        // Anki's duplicate check looks at the first field only, so it is only
        // meaningful when that field is Front.
        if (model.fieldNames.first() == FRONT && store.hasDuplicate(model.id, front)) {
            throw BridgeException("\"$front\" is already in AnkiDroid")
        }

        return store.addNote(model.id, deckId, fields, splitTags(tags))
    }

    /** The notes of [deck] as the JSON array the Go adapter decodes. */
    fun findNotes(deck: String): String {
        val fieldNames = HashMap<Long, List<String>?>()
        val notes = store.findNotes(deckQuery(deck)).mapNotNull { row ->
            val names = fieldNames.getOrPut(row.modelId) { store.fieldNames(row.modelId) }
                ?: return@mapNotNull null
            val frontAt = names.indexOf(FRONT)
            val backAt = names.indexOf(BACK)
            // Other note types (cloze, localized "Basic") cannot be filled in.
            if (frontAt < 0 || backAt < 0) return@mapNotNull null

            NoteJson(
                id = row.id,
                front = row.fields.getOrElse(frontAt) { "" },
                back = row.fields.getOrElse(backAt) { "" },
                tags = row.tags,
            )
        }

        return encodeNotes(notes)
    }

    /** Overwrites one named field of a note, leaving the others as they are. */
    fun updateField(noteId: Long, field: String, value: String) {
        val note = store.note(noteId) ?: throw BridgeException("note $noteId not found")
        val fields = store.fieldNames(note.modelId)?.let { replaceField(it, note.fields, field, value) }
            ?: throw BridgeException("note $noteId has no field \"$field\"")

        store.updateFields(noteId, fields)
    }

    /**
     * The note type new notes are created with: "Basic" when it has Front and
     * Back fields, else our own. AnkiDroid localizes the stock note types (and
     * their field names), so on a non-English install "Basic" may not qualify;
     * then a dedicated type is created once.
     */
    private fun noteModel(): Model = synchronized(lock) {
        noteModel?.let { return it }

        val models = store.models()
        val found = PREFERRED_MODELS.firstNotNullOfOrNull { name ->
            models.entries
                .filter { it.value == name }
                .firstNotNullOfOrNull { (id, _) ->
                    store.fieldNames(id)?.takeIf { FRONT in it && BACK in it }?.let { Model(id, it) }
                }
        }

        val model = found ?: run {
            val id = store.addBasicModel(OWN_MODEL)
            Model(id, store.fieldNames(id) ?: listOf(FRONT, BACK))
        }

        noteModel = model
        model
    }

    companion object {
        const val OWN_MODEL = "Basic (anki-deutsch)"
        private val PREFERRED_MODELS = listOf("Basic", OWN_MODEL)
    }
}
