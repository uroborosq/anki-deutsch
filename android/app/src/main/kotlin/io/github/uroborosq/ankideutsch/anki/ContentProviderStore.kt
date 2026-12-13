package io.github.uroborosq.ankideutsch.anki

import android.content.Context
import android.net.Uri
import com.ichi2.anki.FlashCardsContract
import com.ichi2.anki.api.AddContentApi

/**
 * [AnkiStore] on AnkiDroid's public API (a ContentProvider). Deliberately free
 * of logic: it needs a device to run, so every decision lives in
 * [AnkiDroidBridge], which is unit-tested.
 */
class ContentProviderStore(context: Context) : AnkiStore {
    private val resolver = context.contentResolver
    private val api = AddContentApi(context)

    override fun decks(): Map<Long, String> = api.deckList ?: noAnswer("deck list")

    override fun models(): Map<Long, String> = api.modelList ?: noAnswer("note types")

    override fun fieldNames(modelId: Long): List<String>? = api.getFieldList(modelId)?.toList()

    override fun addModel(spec: NoteTypeSpec): Long =
        api.addNewCustomModel(
            spec.name,
            spec.fields.toTypedArray(),
            spec.templates.map { it.name }.toTypedArray(),
            spec.templates.map { it.question }.toTypedArray(),
            spec.templates.map { it.answer }.toTypedArray(),
            spec.css,
            null, // no default deck: notes are added to the deck the user picked
            null, // sort by the first field
        ) ?: noAnswer("new note type")

    override fun hasDuplicate(modelId: Long, firstField: String): Boolean =
        !api.findDuplicateNotes(modelId, firstField).isNullOrEmpty()

    override fun addNote(modelId: Long, deckId: Long, fields: List<String>, tags: List<String>): Long =
        api.addNote(modelId, deckId, fields.toTypedArray(), tags.toSet()) ?: noAnswer("new note")

    override fun findNotes(search: String): List<NoteRow> =
        // For this URI the selection is an Anki browser search string.
        query(FlashCardsContract.Note.CONTENT_URI, search)

    override fun note(id: Long): NoteRow? =
        query(Uri.withAppendedPath(FlashCardsContract.Note.CONTENT_URI, id.toString()), null).firstOrNull()

    override fun updateFields(id: Long, fields: List<String>) {
        if (!api.updateNoteFields(id, fields.toTypedArray())) noAnswer("update of note $id")
    }

    private fun query(uri: Uri, selection: String?): List<NoteRow> {
        // AnkiDroid answers a search without matches (an empty deck) with a
        // null cursor rather than an empty one.
        val cursor = resolver.query(uri, PROJECTION, selection, null, null) ?: return emptyList()

        return cursor.use {
            val id = it.getColumnIndexOrThrow(FlashCardsContract.Note._ID)
            val mid = it.getColumnIndexOrThrow(FlashCardsContract.Note.MID)
            val flds = it.getColumnIndexOrThrow(FlashCardsContract.Note.FLDS)
            val tags = it.getColumnIndexOrThrow(FlashCardsContract.Note.TAGS)

            buildList {
                while (it.moveToNext()) {
                    add(
                        NoteRow(
                            id = it.getLong(id),
                            modelId = it.getLong(mid),
                            fields = splitFields(it.getString(flds).orEmpty()),
                            tags = splitTags(it.getString(tags).orEmpty()),
                        ),
                    )
                }
            }
        }
    }

    private fun noAnswer(what: String): Nothing = throw IllegalStateException("AnkiDroid did not answer ($what)")

    companion object {
        const val PERMISSION = "com.ichi2.anki.permission.READ_WRITE_DATABASE"

        private val PROJECTION = arrayOf(
            FlashCardsContract.Note._ID,
            FlashCardsContract.Note.MID,
            FlashCardsContract.Note.FLDS,
            FlashCardsContract.Note.TAGS,
        )

        fun isInstalled(context: Context): Boolean = AddContentApi.getAnkiDroidPackageName(context) != null
    }
}
