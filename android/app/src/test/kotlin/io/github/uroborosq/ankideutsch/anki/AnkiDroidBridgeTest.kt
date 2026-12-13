package io.github.uroborosq.ankideutsch.anki

import org.json.JSONArray
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

/** The note type as the Go core sends it with every add. */
private const val TYPE =
    """{"name":"anki-deutsch","fields":["Front","Back","Translation"],""" +
        """"templates":[{"name":"Deutsch → Russisch","question":"{{Front}}","answer":"{{Back}}"},""" +
        """{"name":"Russisch → Deutsch","question":"{{Translation}}","answer":"{{Front}}"}],""" +
        """"css":".card {}"}"""

private val OWN_FIELDS = listOf("Front", "Back", "Translation")

private class FakeStore : AnkiStore {
    val deckMap = mutableMapOf(1L to "Default", 10L to "Deutsch::A1")
    val modelMap = mutableMapOf(100L to "Basic")
    val fields = mutableMapOf(100L to listOf("Front", "Back"))
    val notes = mutableMapOf<Long, NoteRow>()
    val duplicates = mutableSetOf<String>()

    data class Added(val modelId: Long, val deckId: Long, val fields: List<String>, val tags: List<String>)

    val added = mutableListOf<Added>()
    val updated = mutableListOf<Pair<Long, List<String>>>()
    val createdModels = mutableListOf<NoteTypeSpec>()
    var modelsFail = false
    val searches = mutableListOf<String>()
    var modelsCalls = 0
    var fieldNamesCalls = 0

    override fun decks(): Map<Long, String> = deckMap

    override fun models(): Map<Long, String> {
        modelsCalls++
        if (modelsFail) throw IllegalStateException("AnkiDroid did not answer (note types)")
        return modelMap
    }

    override fun fieldNames(modelId: Long): List<String>? {
        fieldNamesCalls++
        return fields[modelId]
    }

    override fun addModel(spec: NoteTypeSpec): Long {
        createdModels += spec
        val id = 900L + createdModels.size
        modelMap[id] = spec.name
        fields[id] = spec.fields
        return id
    }

    override fun hasDuplicate(modelId: Long, firstField: String): Boolean = firstField in duplicates

    override fun addNote(modelId: Long, deckId: Long, fields: List<String>, tags: List<String>): Long {
        added += Added(modelId, deckId, fields, tags)
        return 5000L + added.size
    }

    override fun findNotes(search: String): List<NoteRow> {
        searches += search
        return notes.values.toList()
    }

    override fun note(id: Long): NoteRow? = notes[id]

    override fun updateFields(id: Long, fields: List<String>) {
        updated += id to fields
    }
}

class AnkiDroidBridgeTest {
    private val store = FakeStore()
    private val bridge = AnkiDroidBridge(store)

    @Test
    fun `deckNames returns sorted names`() {
        store.deckMap[2L] = "arbeit"

        val names = JSONArray(bridge.deckNames())

        assertEquals(listOf("arbeit", "Default", "Deutsch::A1"), List(names.length()) { names.getString(it) })
    }

    /** An anki-deutsch note type that is already in AnkiDroid. */
    private fun ownType(id: Long, fields: List<String> = OWN_FIELDS) {
        store.modelMap[id] = "anki-deutsch"
        store.fields[id] = fields
    }

    private fun add(deck: String = "Default", front: String = "w", back: String = "t", translation: String = "r") =
        bridge.addNote(deck, TYPE, front, back, translation, "german auto")

    @Test
    fun `addNote creates the note type from the spec`() {
        val id = add("Deutsch::A1", "das Obst", "фрукты\nPlural: —", "фрукты")

        assertEquals(5001L, id)
        assertEquals(listOf(decodeNoteType(TYPE)), store.createdModels)
        // The stock Basic type is there, but new notes never go into it.
        assertEquals(
            listOf(
                FakeStore.Added(901L, 10L, listOf("das Obst", "фрукты\nPlural: —", "фрукты"), listOf("german", "auto")),
            ),
            store.added,
        )
    }

    @Test
    fun `addNote reuses a note type with the fields and places them by name`() {
        ownType(200L, listOf("Translation", "Extra", "Back", "Front"))

        add(front = "das Obst", back = "фрукты", translation = "плоды")

        assertTrue(store.createdModels.isEmpty())
        assertEquals(200L, store.added.single().modelId)
        assertEquals(listOf("плоды", "", "фрукты", "das Obst"), store.added.single().fields)
    }

    @Test
    fun `addNote stores an empty translation`() {
        ownType(200L)

        add(front = "das Haus", back = "Plural: die Häuser", translation = "")

        assertEquals(listOf("das Haus", "Plural: die Häuser", ""), store.added.single().fields)
    }

    @Test
    fun `addNote picks the lowest id among same-named types with the fields`() {
        // After a sync that merged two devices' types AnkiDroid may list both.
        ownType(300L)
        ownType(200L)
        ownType(150L, listOf("Front", "Back"))

        add()

        assertEquals(200L, store.added.single().modelId)
        assertTrue(store.createdModels.isEmpty())
    }

    @Test
    fun `addNote refuses a note type lacking a field`() {
        ownType(200L, listOf("Front", "Back"))

        val e = assertThrows(BridgeException::class.java) { add() }

        assertEquals("note type \"anki-deutsch\" lacks field \"Translation\"", e.message)
        // The user's type is not altered, no twin is created, nothing is added.
        assertTrue(store.createdModels.isEmpty())
        assertTrue(store.added.isEmpty())
    }

    @Test
    fun `addNote fails for an unknown deck`() {
        val e = assertThrows(BridgeException::class.java) { add(deck = "Nope") }

        assertEquals("deck \"Nope\" not found in AnkiDroid", e.message)
        assertTrue(store.added.isEmpty())
    }

    @Test
    fun `addNote refuses a duplicate`() {
        store.duplicates += "das Obst"

        val e = assertThrows(BridgeException::class.java) { add(front = "das Obst") }

        assertEquals("\"das Obst\" is already in AnkiDroid", e.message)
        assertTrue(store.added.isEmpty())
    }

    @Test
    fun `addNote resolves the note type only once`() {
        add(front = "a")
        add(front = "b")

        assertEquals(1, store.modelsCalls)
        assertEquals(1, store.createdModels.size)
        assertEquals(2, store.added.size)
    }

    @Test
    fun `addNote checks the note type again after a failure`() {
        store.modelsFail = true
        assertThrows(IllegalStateException::class.java) { add() }

        store.modelsFail = false
        add()

        assertEquals(1, store.added.size)
    }

    @Test
    fun `findNotes carries the translation of types that have one`() {
        ownType(200L)
        store.notes[7L] = NoteRow(7L, 200L, listOf("das Obst", "", "моё"), emptyList())
        store.notes[8L] = NoteRow(8L, 100L, listOf("das Haus", ""), emptyList())

        val json = JSONArray(bridge.findNotes("Default"))

        assertEquals("моё", json.getJSONObject(0).getString("translation"))
        assertEquals("", json.getJSONObject(1).getString("translation"))
    }

    @Test
    fun `findNotes searches the escaped deck query and maps fields by name`() {
        store.fields[100L] = listOf("Back", "Front")
        store.notes[7L] = NoteRow(7L, 100L, listOf("", "das Obst"), listOf("german"))

        val json = JSONArray(bridge.findNotes("My \"deck\""))

        assertEquals(listOf("deck:\"My \\\"deck\\\"\""), store.searches)
        assertEquals(1, json.length())
        val note = json.getJSONObject(0)
        assertEquals(7L, note.getLong("id"))
        assertEquals("das Obst", note.getString("front"))
        assertEquals("", note.getString("back"))
        assertEquals("german", note.getJSONArray("tags").getString(0))
    }

    @Test
    fun `findNotes skips notes without Front and Back`() {
        store.modelMap[300L] = "Cloze"
        store.fields[300L] = listOf("Text", "Extra")
        store.notes[7L] = NoteRow(7L, 100L, listOf("w", ""), emptyList())
        store.notes[8L] = NoteRow(8L, 300L, listOf("{{c1::x}}", ""), emptyList())
        store.notes[9L] = NoteRow(9L, 404L, listOf("orphan"), emptyList())

        val json = JSONArray(bridge.findNotes("Default"))

        assertEquals(1, json.length())
        assertEquals(7L, json.getJSONObject(0).getLong("id"))
    }

    @Test
    fun `findNotes reads field names once per model`() {
        store.notes[7L] = NoteRow(7L, 100L, listOf("a", ""), emptyList())
        store.notes[8L] = NoteRow(8L, 100L, listOf("b", ""), emptyList())

        bridge.findNotes("Default")

        assertEquals(1, store.fieldNamesCalls)
    }

    @Test
    fun `findNotes treats a missing field value as empty`() {
        store.notes[7L] = NoteRow(7L, 100L, listOf("w"), emptyList())

        val note = JSONArray(bridge.findNotes("Default")).getJSONObject(0)

        assertEquals("w", note.getString("front"))
        assertEquals("", note.getString("back"))
    }

    @Test
    fun `updateField keeps the other fields`() {
        store.fields[100L] = listOf("Front", "Back", "Extra")
        store.notes[7L] = NoteRow(7L, 100L, listOf("w", "", "extra"), emptyList())

        bridge.updateField(7L, "Back", "new")

        assertEquals(listOf(7L to listOf("w", "new", "extra")), store.updated)
    }

    @Test
    fun `updateField fails for a missing note`() {
        val e = assertThrows(BridgeException::class.java) { bridge.updateField(7L, "Back", "x") }

        assertEquals("note 7 not found", e.message)
    }

    @Test
    fun `updateField fails when the note type cannot be read`() {
        // Not "field missing": reporting the note as updated would be a lie.
        store.notes[7L] = NoteRow(7L, 404L, listOf("w", ""), emptyList())

        val e = assertThrows(BridgeException::class.java) { bridge.updateField(7L, "Back", "x") }

        assertEquals("note type of note 7 not found", e.message)
        assertTrue(store.updated.isEmpty())
    }

    @Test
    fun `addNote does not create a twin when the note type cannot be read`() {
        store.modelMap[200L] = "anki-deutsch" // listed, but its fields are unknown

        val e = assertThrows(BridgeException::class.java) { add() }

        assertEquals("note type \"anki-deutsch\" (200) cannot be read", e.message)
        assertTrue(store.createdModels.isEmpty())
        assertTrue(store.added.isEmpty())
    }

    @Test
    fun `updateField skips a field the note type lacks`() {
        // A scan proposes Translation for every note; a Basic note has none.
        store.notes[7L] = NoteRow(7L, 100L, listOf("w", ""), emptyList())

        bridge.updateField(7L, "Translation", "x")

        assertTrue(store.updated.isEmpty())
    }
}
