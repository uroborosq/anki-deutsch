// Pure helpers for AnkiDroid's storage formats and for the JSON shapes the Go
// adapter (internal/flashcard/ankidroid) decodes. No Android framework types,
// so everything here runs in JVM unit tests.
package io.github.uroborosq.ankideutsch.anki

import org.json.JSONArray
import org.json.JSONObject

const val FRONT = "Front"
const val BACK = "Back"

/** Anki joins a note's fields into one column with the unit separator. */
private const val FIELD_SEPARATOR = '\u001f'

/** Splits a FLDS column; empty fields (also trailing ones) are kept. */
fun splitFields(flds: String): List<String> = flds.split(FIELD_SEPARATOR)

fun joinFields(fields: List<String>): String = fields.joinToString(FIELD_SEPARATOR.toString())

/** Splits Anki's space-separated tag string. */
fun splitTags(tags: String): List<String> = tags.split(Regex("\\s+")).filter { it.isNotEmpty() }

/**
 * Anki browser search for the notes of one deck (and, as in Anki itself, of
 * its subdecks). Besides the quote, Anki's wildcards _ and * are escaped: they
 * are active even inside quotes, and "Deutsch_A1" would otherwise also match
 * a deck named "Deutsch-A1".
 */
fun deckQuery(deck: String): String =
    "deck:\"" + deck.replace(Regex("[\\\\\"*_]")) { "\\" + it.value } + "\""

/**
 * Field values for a new note of a model with [fieldNames]: empty except at
 * the Front/Back positions. Null when the model lacks either field.
 */
fun placeFields(fieldNames: List<String>, front: String, back: String): List<String>? {
    val frontAt = fieldNames.indexOf(FRONT)
    val backAt = fieldNames.indexOf(BACK)
    if (frontAt < 0 || backAt < 0) return null

    return List(fieldNames.size) { i ->
        when (i) {
            frontAt -> front
            backAt -> back
            else -> ""
        }
    }
}

/**
 * [fields] with the field named [field] set to [value], padded to the model's
 * field count. Null when the model has no such field.
 */
fun replaceField(fieldNames: List<String>, fields: List<String>, field: String, value: String): List<String>? {
    val at = fieldNames.indexOf(field)
    if (at < 0) return null

    return List(maxOf(fieldNames.size, fields.size)) { i ->
        if (i == at) value else fields.getOrElse(i) { "" }
    }
}

fun encodeStrings(items: List<String>): String {
    val array = JSONArray()
    items.forEach { array.put(it) }
    return array.toString()
}

/** One element of the FindNotes JSON array. */
data class NoteJson(val id: Long, val front: String, val back: String, val tags: List<String>)

fun encodeNotes(notes: List<NoteJson>): String {
    val array = JSONArray()
    for (note in notes) {
        val tags = JSONArray()
        note.tags.forEach { tags.put(it) }
        array.put(
            JSONObject()
                .put("id", note.id)
                .put("front", note.front)
                .put("back", note.back)
                .put("tags", tags),
        )
    }
    return array.toString()
}
