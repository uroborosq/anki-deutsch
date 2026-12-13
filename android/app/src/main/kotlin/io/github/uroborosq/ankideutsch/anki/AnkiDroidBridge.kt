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

    /**
     * Creates a note in [deck] with the note type [noteType] (the JSON the Go
     * core sends, see [decodeNoteType]); [tags] is space-separated. An empty
     * [translation] is stored as is: Anki then makes no reverse card.
     */
    fun addNote(deck: String, noteType: String, front: String, back: String, translation: String, tags: String): Long {
        val deckId = store.decks().entries.firstOrNull { it.value == deck }?.key
            ?: throw BridgeException("deck \"$deck\" not found in AnkiDroid")

        val model = noteModel(decodeNoteType(noteType))
        val fields = placeFields(model.fieldNames, mapOf(FRONT to front, BACK to back, TRANSLATION to translation))
            ?: throw BridgeException("note type \"anki-deutsch\" has no Front, Back and Translation fields")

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
            // Only the app's own note type has it; -1 reads as empty.
            val translationAt = names.indexOf(TRANSLATION)

            NoteJson(
                id = row.id,
                front = row.fields.getOrElse(frontAt) { "" },
                back = row.fields.getOrElse(backAt) { "" },
                translation = row.fields.getOrElse(translationAt) { "" },
                tags = row.tags,
            )
        }

        return encodeNotes(notes)
    }

    /**
     * Overwrites one named field of a note, leaving the others as they are. A
     * field the note's type lacks is skipped: a scan proposes a Translation for
     * every note, and the older Front/Back types have nowhere to put it.
     */
    fun updateField(noteId: Long, field: String, value: String) {
        val note = store.note(noteId) ?: throw BridgeException("note $noteId not found")
        val names = store.fieldNames(note.modelId)
            ?: throw BridgeException("note type of note $noteId not found")
        val fields = replaceField(names, note.fields, field, value) ?: return

        store.updateFields(noteId, fields)
    }

    /**
     * The note type new notes are created with: the one named as [spec] says
     * that has all of its fields, created from [spec] when there is none of
     * that name. A same-named type without the fields is the user's own and is
     * neither altered nor shadowed by a twin; the add is refused instead.
     *
     * After a sync that merged the types two devices created independently,
     * several may carry the name: the lowest id wins, so every device picks
     * the same one. Only success is cached, so a failure is checked again.
     */
    private fun noteModel(spec: NoteTypeSpec): Model = synchronized(lock) {
        noteModel?.let { return it }

        val candidates = store.models().filterValues { it == spec.name }.keys.sorted()
            .map { id ->
                // Guessing "no such type" here would create a twin of it.
                val names = store.fieldNames(id)
                    ?: throw BridgeException("note type \"${spec.name}\" ($id) cannot be read")
                Model(id, names)
            }

        val model = candidates.firstOrNull { it.fieldNames.containsAll(spec.fields) }
            ?: candidates.firstOrNull()?.let { incomplete ->
                val missing = spec.fields.first { it !in incomplete.fieldNames }
                throw BridgeException("note type \"${spec.name}\" lacks field \"$missing\"")
            }
            ?: store.addModel(spec).let { id -> Model(id, store.fieldNames(id) ?: spec.fields) }

        noteModel = model
        model
    }
}
