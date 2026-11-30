package io.github.uroborosq.ankideutsch.anki

import org.json.JSONArray
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

private class FakeStore : AnkiStore {
    val deckMap = mutableMapOf(1L to "Default", 10L to "Deutsch::A1")
    val modelMap = mutableMapOf(100L to "Basic")
    val fields = mutableMapOf(100L to listOf("Front", "Back"))
    val notes = mutableMapOf<Long, NoteRow>()
    val duplicates = mutableSetOf<String>()

    data class Added(val modelId: Long, val deckId: Long, val fields: List<String>, val tags: List<String>)

    val added = mutableListOf<Added>()
    val updated = mutableListOf<Pair<Long, List<String>>>()
    val createdModels = mutableListOf<String>()
    val searches = mutableListOf<String>()
    var modelsCalls = 0
    var fieldNamesCalls = 0

    override fun decks(): Map<Long, String> = deckMap

    override fun models(): Map<Long, String> {
        modelsCalls++
        return modelMap
    }

    override fun fieldNames(modelId: Long): List<String>? {
        fieldNamesCalls++
        return fields[modelId]
    }

    override fun addBasicModel(name: String): Long {
        createdModels += name
        val id = 900L + createdModels.size
        modelMap[id] = name
        fields[id] = listOf("Front", "Back")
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

    @Test
    fun `addNote uses Basic and places fields by name`() {
        store.fields[100L] = listOf("Back", "Front")

        val id = bridge.addNote("Deutsch::A1", "das Obst", "фрукты", "german auto")

        assertEquals(5001L, id)
        assertEquals(
            listOf(FakeStore.Added(100L, 10L, listOf("фрукты", "das Obst"), listOf("german", "auto"))),
            store.added,
        )
    }

    @Test
    fun `addNote fails for an unknown deck`() {
        val e = assertThrows(BridgeException::class.java) { bridge.addNote("Nope", "w", "t", "") }

        assertEquals("deck \"Nope\" not found in AnkiDroid", e.message)
        assertTrue(store.added.isEmpty())
    }

    @Test
    fun `addNote skips a Basic model without Front and Back and creates its own`() {
        store.fields[100L] = listOf("Вопрос", "Ответ")

        bridge.addNote("Default", "w", "t", "")

        assertEquals(listOf("Basic (anki-deutsch)"), store.createdModels)
        assertEquals(901L, store.added.single().modelId)
    }

    @Test
    fun `addNote reuses its own model when it exists`() {
        store.modelMap.clear()
        store.modelMap[200L] = "Basic (anki-deutsch)"
        store.fields[200L] = listOf("Front", "Back")

        bridge.addNote("Default", "w", "t", "")

        assertTrue(store.createdModels.isEmpty())
        assertEquals(200L, store.added.single().modelId)
    }

    @Test
    fun `addNote refuses a duplicate`() {
        store.duplicates += "das Obst"

        val e = assertThrows(BridgeException::class.java) { bridge.addNote("Default", "das Obst", "t", "") }

        assertEquals("\"das Obst\" is already in AnkiDroid", e.message)
        assertTrue(store.added.isEmpty())
    }

    @Test
    fun `addNote resolves the model only once`() {
        bridge.addNote("Default", "a", "t", "")
        bridge.addNote("Default", "b", "t", "")

        assertEquals(1, store.modelsCalls)
        assertEquals(2, store.added.size)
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
    fun `updateField fails for an unknown field`() {
        store.notes[7L] = NoteRow(7L, 100L, listOf("w", ""), emptyList())

        val e = assertThrows(BridgeException::class.java) { bridge.updateField(7L, "Text", "x") }

        assertEquals("note 7 has no field \"Text\"", e.message)
        assertTrue(store.updated.isEmpty())
    }
}
