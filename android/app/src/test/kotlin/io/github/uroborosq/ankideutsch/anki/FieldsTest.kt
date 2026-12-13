package io.github.uroborosq.ankideutsch.anki

import org.json.JSONArray
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class FieldsTest {
    @Test
    fun `splitFields keeps trailing empty fields`() =
        assertEquals(listOf("das Obst", "", ""), splitFields("das Obst\u001f\u001f"))

    @Test
    fun `joinFields round-trips splitFields`() =
        assertEquals("a\u001f\u001fb", joinFields(splitFields("a\u001f\u001fb")))

    @Test
    fun `splitTags drops blanks`() = assertEquals(listOf("german", "auto"), splitTags(" german  auto "))

    @Test
    fun `splitTags of blank is empty`() = assertEquals(emptyList<String>(), splitTags(" "))

    @Test
    fun `deckQuery quotes the deck`() = assertEquals("deck:\"Deutsch::A1\"", deckQuery("Deutsch::A1"))

    @Test
    fun `deckQuery escapes quotes and backslashes`() =
        assertEquals("deck:\"a\\\"b\\\\c\"", deckQuery("a\"b\\c"))

    // In Anki's search syntax _ and * are wildcards even inside quotes: left
    // unescaped, "Deutsch_A1" would also match the deck "Deutsch-A1".
    @Test
    fun `deckQuery escapes wildcards`() =
        assertEquals("deck:\"Deutsch\\_A1 \\*neu\\*\"", deckQuery("Deutsch_A1 *neu*"))

    @Test
    fun `placeFields puts values at the named positions`() =
        assertEquals(
            listOf("", "r", "w", "t"),
            placeFields(
                listOf("Extra", "Translation", "Front", "Back"),
                mapOf("Front" to "w", "Back" to "t", "Translation" to "r"),
            ),
        )

    @Test
    fun `placeFields is null without one of the fields`() =
        assertNull(placeFields(listOf("Front", "Text"), mapOf("Front" to "w", "Back" to "t")))

    @Test
    fun `decodeNoteType reads the shape the Go core sends`() {
        val spec = decodeNoteType(
            """{"name":"anki-deutsch","fields":["Front","Back","Translation"],
               "templates":[{"name":"Deutsch → Russisch","question":"{{Front}}","answer":"{{Back}}"},
                            {"name":"Russisch → Deutsch","question":"{{Translation}}","answer":"{{Front}}"}],
               "css":".card { white-space: pre-wrap; }"}""",
        )

        assertEquals(
            NoteTypeSpec(
                name = "anki-deutsch",
                fields = listOf("Front", "Back", "Translation"),
                templates = listOf(
                    TemplateSpec("Deutsch → Russisch", "{{Front}}", "{{Back}}"),
                    TemplateSpec("Russisch → Deutsch", "{{Translation}}", "{{Front}}"),
                ),
                css = ".card { white-space: pre-wrap; }",
            ),
            spec,
        )
    }

    @Test
    fun `replaceField replaces one field and pads`() =
        assertEquals(listOf("w", "new"), replaceField(listOf("Front", "Back"), listOf("w"), "Back", "new"))

    @Test
    fun `replaceField is null for an unknown field`() =
        assertNull(replaceField(listOf("Front", "Back"), listOf("w", ""), "Text", "x"))

    @Test
    fun `encodeNotes writes the bridge shape`() {
        val json = JSONArray(encodeNotes(listOf(NoteJson(7, "das \"Obst\"", "", "фрукты", listOf("german")))))

        assertEquals(1, json.length())
        val note = json.getJSONObject(0)
        assertEquals(setOf("id", "front", "back", "translation", "tags"), note.keys().asSequence().toSet())
        assertEquals(7L, note.getLong("id"))
        assertEquals("das \"Obst\"", note.getString("front"))
        assertEquals("", note.getString("back"))
        assertEquals("фрукты", note.getString("translation"))
        assertEquals(listOf("german"), strings(note.getJSONArray("tags")))
    }

    @Test
    fun `encodeStrings escapes`() =
        assertEquals(listOf("a\"b", "ü"), strings(JSONArray(encodeStrings(listOf("a\"b", "ü")))))

    // Only the org.json calls that also exist on Android are used here.
    private fun strings(array: JSONArray): List<String> = List(array.length()) { array.getString(it) }
}
