package io.github.uroborosq.ankideutsch.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.ViewModelStore
import io.github.uroborosq.ankideutsch.core.ApplyOutcome
import io.github.uroborosq.ankideutsch.core.Card
import io.github.uroborosq.ankideutsch.core.Completion
import io.github.uroborosq.ankideutsch.core.Core
import io.github.uroborosq.ankideutsch.core.ScanItem
import io.github.uroborosq.ankideutsch.core.ScanSession
import io.github.uroborosq.ankideutsch.core.Variant
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.io.IOException

private val obst = Card("das Obst", "фрукты", translation = "фрукты", tags = "german auto")
private val derSee = Card("der See", "озеро", translation = "озеро", tags = "german auto")
private val dieSee = Card("die See", "море", translation = "море", tags = "german auto")

private class FakeCore : Core {
    override var offline = false
    var deckList = listOf("Default", "Deutsch")
    var decksError: Exception? = null
    val dictionary = mutableMapOf(
        "Obst" to listOf(Variant(obst, preselected = true, properName = false)),
        "See" to listOf(
            Variant(derSee, preselected = true, properName = false),
            Variant(dieSee, preselected = false, properName = false),
        ),
    )
    var previewError: Exception? = null
    val completions = mutableMapOf<String, List<Completion>>()
    var addError: Exception? = null

    /** Per-front add failures, for batches where only some cards fail. */
    val addErrors = mutableMapOf<String, Exception>()
    var scanItems = listOf(
        ScanItem("Haus", "das Haus", "Plural: die Häuser", skipped = false, reason = "", choiceCount = 1, choice = 0),
        ScanItem("Xyz", "Xyz", "", skipped = true, reason = "not found", choiceCount = 0, choice = 0),
        ScanItem("lernen", "lernen", "Partizip II: gelernt", skipped = false, reason = "", choiceCount = 1, choice = 0),
    )

    /** The (front, preview) of each choice of an ambiguous scan item, by lemma. */
    val scanChoices = mutableMapOf<String, List<Pair<String, String>>>()
    var scanError: Exception? = null
    var applyOutcome = ApplyOutcome(updated = 2, failed = 0)
    var applyError: Exception? = null

    /** Called at the start of each [complete] / [preview], to look at the screen while a request runs. */
    var onComplete: (String) -> Unit = {}
    var onPreview: (String) -> Unit = {}

    var decksCalls = 0
    val previewed = mutableListOf<String>()
    val completed = mutableListOf<String>()
    val added = mutableListOf<Pair<String, Card>>()
    val scanned = mutableListOf<String>()
    val nextChoices = mutableListOf<Int>()
    val applied = mutableListOf<Set<Int>>()
    var closed = 0

    override fun close() {
        closed++
    }

    override fun decks(): List<String> {
        decksCalls++
        decksError?.let { throw it }
        return deckList
    }

    override fun preview(lemma: String): List<Variant> {
        onPreview(lemma)
        previewed += lemma
        previewError?.let { throw it }
        return dictionary[lemma].orEmpty()
    }

    override fun complete(text: String): List<Completion> {
        onComplete(text)
        completed += text
        return completions[text].orEmpty()
    }

    override fun add(deck: String, card: Card): Long {
        addError?.let { throw it }
        addErrors[card.front]?.let { throw it }
        added += deck to card
        return 1700000000000L + added.size
    }

    override fun scan(deck: String): ScanSession {
        scanned += deck
        scanError?.let { throw it }
        return object : ScanSession {
            override val items = scanItems.toMutableList()

            override fun nextChoice(index: Int): ScanItem {
                nextChoices += index
                val item = items[index]
                val choice = (item.choice + 1) % item.choiceCount
                val (front, preview) = scanChoices.getValue(item.lemma)[choice]
                return item.copy(front = front, preview = preview, choice = choice).also { items[index] = it }
            }

            override fun apply(selected: Set<Int>): ApplyOutcome {
                applied += selected
                applyError?.let { throw it }
                return applyOutcome
            }
        }
    }
}

@OptIn(ExperimentalCoroutinesApi::class)
class MainViewModelTest {
    private val dispatcher = StandardTestDispatcher()
    private val core = FakeCore()
    private val vm = MainViewModel(io = dispatcher)

    private var factoryCalls = 0
    private var factoryError: Exception? = null
    private var installError: Exception? = null
    private var installs = 0

    /** Whether the Core built after an install finds a readable dictionary. */
    private var installedFileOpens = true

    @Before
    fun setUp() = Dispatchers.setMain(dispatcher)

    @After
    fun tearDown() = Dispatchers.resetMain()

    private fun idle() = dispatcher.scheduler.advanceUntilIdle()

    private val screen get() = vm.screen.value

    private fun start() {
        vm.start(
            coreFactory = {
                factoryCalls++
                factoryError?.let { throw it }
                core
            },
            installDictionary = { onProgress ->
                installs++
                onProgress(1024)
                installError?.let { throw it }
                core.offline = installedFileOpens
            },
        )
        idle()
    }

    /** Start and walk to the word input of "Deutsch". */
    private fun startAtInput(word: String = "") {
        start()
        vm.selectDeck("Deutsch")
        vm.chooseAdd()
        if (word.isNotEmpty()) vm.onWordChange(word)
    }

    private fun startAtPreview() {
        startAtInput("Obst")
        vm.lookup()
        idle()
    }

    private fun startAtScanList() {
        start()
        vm.selectDeck("Deutsch")
        vm.chooseScan()
        idle()
    }

    // --- start ---

    @Test
    fun `starts in Loading`() = assertTrue(screen is Screen.Loading)

    @Test
    fun `start loads the decks`() {
        start()

        assertEquals(Screen.Decks(listOf("Default", "Deutsch")), screen)
        assertEquals(DictStatus.Live, vm.dict.value)
    }

    @Test
    fun `start reports an offline dictionary`() {
        core.offline = true

        start()

        assertEquals(DictStatus.Offline, vm.dict.value)
    }

    @Test
    fun `start twice builds the core once`() {
        start()
        start()

        assertEquals(1, factoryCalls)
        assertEquals(1, core.decksCalls)
    }

    @Test
    fun `core failure while loading decks shows Fatal`() {
        core.decksError = SecurityException("Permission not granted for: getDecks")

        start()

        assertEquals(Screen.Fatal("Permission not granted for: getDecks"), screen)
    }

    @Test
    fun `factory failure shows Fatal`() {
        factoryError = IllegalStateException("dictionary schema version 9")

        start()

        assertEquals(Screen.Fatal("dictionary schema version 9"), screen)
    }

    @Test
    fun `retry after Fatal reloads the decks`() {
        core.decksError = IOException("boom")
        start()
        core.decksError = null

        vm.retry()
        idle()

        assertEquals(Screen.Decks(listOf("Default", "Deutsch")), screen)
    }

    @Test
    fun `start after a failure tries again`() {
        factoryError = IOException("boom")
        start()
        factoryError = null

        start()

        assertEquals(Screen.Decks(listOf("Default", "Deutsch")), screen)
    }

    // --- navigation ---

    @Test
    fun `selecting a deck shows the mode menu`() {
        start()

        vm.selectDeck("Deutsch")

        assertEquals(Screen.Mode("Deutsch"), screen)
    }

    @Test
    fun `chooseAdd opens an empty input`() {
        startAtInput()

        assertEquals(Screen.Input("Deutsch"), screen)
    }

    @Test
    fun `back walks up to the decks without reloading them`() {
        startAtInput()

        assertTrue(vm.back())
        assertEquals(Screen.Mode("Deutsch"), screen)
        assertTrue(vm.back())
        assertEquals(Screen.Decks(listOf("Default", "Deutsch")), screen)
        assertEquals(1, core.decksCalls)
    }

    @Test
    fun `back on the decks closes the app`() {
        start()

        assertFalse(vm.back())
    }

    @Test
    fun `back on Fatal closes the app`() {
        core.decksError = IOException("boom")
        start()

        assertFalse(vm.back())
    }

    // --- add a word ---

    @Test
    fun `lookup of a blank word does nothing`() {
        startAtInput()
        vm.onWordChange("   ")

        vm.lookup()
        idle()

        assertEquals(Screen.Input("Deutsch", word = "   "), screen)
        assertTrue(core.previewed.isEmpty())
    }

    @Test
    fun `lookup shows busy and then the preview`() {
        startAtInput(" Obst ")

        vm.lookup()
        assertEquals(Screen.Input("Deutsch", word = " Obst ", busy = true), screen)
        idle()

        assertEquals(listOf("Obst"), core.previewed)
        assertEquals(Screen.Preview("Deutsch", " Obst ", Card("das Obst", "фрукты", translation = "фрукты", tags = "german auto")), screen)
    }

    @Test
    fun `lookup of an unknown word keeps the word and shows an error`() {
        startAtInput("Obts")

        vm.lookup()
        idle()

        assertEquals(
            Screen.Input("Deutsch", "Obts", Notice("“Obts” was not found in the dictionary", isError = true)),
            screen,
        )
    }

    @Test
    fun `lookup failure keeps the word and shows the error`() {
        startAtInput("Obst")
        core.previewError = IOException("wiktionary: HTTP 429")

        vm.lookup()
        idle()

        assertEquals(Screen.Input("Deutsch", "Obst", Notice("wiktionary: HTTP 429", isError = true)), screen)
    }

    @Test
    fun `onWordChange clears the notice`() {
        startAtInput("Obts")
        vm.lookup()
        idle()

        vm.onWordChange("Obst")

        assertEquals(Screen.Input("Deutsch", "Obst"), screen)
    }

    @Test
    fun `clear empties the input`() {
        startAtInput("Obts")
        vm.lookup()
        idle()

        vm.clear()

        assertEquals(Screen.Input("Deutsch"), screen)
    }

    @Test
    fun `add stores the card and returns to an empty input with the note id`() {
        startAtPreview()

        vm.add()
        assertTrue((screen as Screen.Preview).busy)
        idle()

        assertEquals(listOf("Deutsch" to Card("das Obst", "фрукты", translation = "фрукты", tags = "german auto")), core.added)
        assertEquals(Screen.Input("Deutsch", "", Notice("Added note 1700000000001", isError = false)), screen)
    }

    @Test
    fun `add failure returns to the input with the word and the error`() {
        startAtPreview()
        core.addError = Exception("\"das Obst\" is already in AnkiDroid")

        vm.add()
        idle()

        assertEquals(
            Screen.Input("Deutsch", "Obst", Notice("\"das Obst\" is already in AnkiDroid", isError = true)),
            screen,
        )
    }

    @Test
    fun `add twice stores the card once`() {
        startAtPreview()

        vm.add()
        vm.add()
        idle()

        assertEquals(1, core.added.size)
    }

    @Test
    fun `cancel from the preview keeps the word`() {
        startAtPreview()

        assertTrue(vm.back())

        assertEquals(Screen.Input("Deutsch", "Obst"), screen)
    }

    @Test
    fun `edit and save replace the card text and keep the tags`() {
        startAtPreview()

        vm.edit()
        assertEquals(Screen.Editor("Deutsch", "Obst", Card("das Obst", "фрукты", translation = "фрукты", tags = "german auto"), manual = false), screen)
        vm.save("das Obst", "фрукты, плоды", " плоды ")

        assertEquals(
            Screen.Preview("Deutsch", "Obst", Card("das Obst", "фрукты, плоды", translation = "плоды", tags = "german auto")),
            screen,
        )
    }

    @Test
    fun `save leaves a cleared translation of a dictionary card empty`() {
        startAtPreview()
        vm.edit()

        // No reverse card is wanted: nothing is copied in behind the user's back.
        vm.save("das Obst", "фрукты", "")

        assertEquals(
            Screen.Preview("Deutsch", "Obst", Card("das Obst", "фрукты", translation = "", tags = "german auto")),
            screen,
        )
    }

    @Test
    fun `a manual card without a translation uses its back as the reverse question`() {
        startAtInput("Quatsch")
        vm.manual()

        vm.save("Quatsch", "ерунда\nчушь", " ")

        assertEquals("ерунда\nчушь", (screen as Screen.Preview).card.translation)
    }

    @Test
    fun `a reverse question copied from the back follows a corrected back`() {
        startAtInput("Quatsch")
        vm.manual()
        vm.save("Quatsch", "ерунда", "")

        // Back had a typo; Translation still shows the copy and is left alone.
        vm.edit()
        vm.save("Quatsch", "ерунда, чушь", "ерунда")

        assertEquals("ерунда, чушь", (screen as Screen.Preview).card.translation)
    }

    @Test
    fun `a reverse question of its own survives a corrected back`() {
        startAtPreview()
        vm.edit()
        vm.save("das Obst", "фрукты\nPlural: —", "фрукты")

        vm.edit()
        vm.save("das Obst", "фрукты, плоды\nPlural: —", "фрукты")

        assertEquals("фрукты", (screen as Screen.Preview).card.translation)
    }

    @Test
    fun `a manual card keeps a typed translation`() {
        startAtInput("Quatsch")
        vm.manual()

        vm.save("Quatsch", "ерунда\nразг.", "ерунда")

        assertEquals("ерунда", (screen as Screen.Preview).card.translation)
    }

    @Test
    fun `save with a blank front does nothing`() {
        startAtPreview()
        vm.edit()

        vm.save("  ", "x", "x")

        assertTrue(screen is Screen.Editor)
    }

    @Test
    fun `cancel from the editor returns to the unedited preview`() {
        startAtPreview()
        vm.edit()

        assertTrue(vm.back())

        assertEquals(Screen.Preview("Deutsch", "Obst", Card("das Obst", "фрукты", translation = "фрукты", tags = "german auto")), screen)
    }

    @Test
    fun `manual opens the editor with the word and the manual tags`() {
        startAtInput(" Quatsch ")

        vm.manual()

        assertEquals(
            Screen.Editor("Deutsch", " Quatsch ", Card("Quatsch", "", translation = "", tags = "german manual"), manual = true),
            screen,
        )
        assertTrue(core.previewed.isEmpty())
    }

    @Test
    fun `manual with a blank word does nothing`() {
        startAtInput()

        vm.manual()

        assertEquals(Screen.Input("Deutsch"), screen)
    }

    @Test
    fun `cancel from the manual editor returns to the input with the word`() {
        startAtInput("Quatsch")
        vm.manual()

        assertTrue(vm.back())

        assertEquals(Screen.Input("Deutsch", "Quatsch"), screen)
    }

    @Test
    fun `a saved manual card is added with the manual tags`() {
        startAtInput("Quatsch")
        vm.manual()
        vm.save("Quatsch", "ерунда", "")

        vm.add()
        idle()

        assertEquals(listOf("Deutsch" to Card("Quatsch", "ерунда", translation = "ерунда", tags = "german manual")), core.added)
    }

    @Test
    fun `back while a lookup runs is ignored`() {
        startAtInput("Obst")
        vm.lookup()

        assertTrue(vm.back())

        assertEquals(Screen.Input("Deutsch", "Obst", busy = true), screen)
    }

    // --- completions ---

    @Test
    fun `completions appear for the typed word`() {
        startAtInput()
        val manch = listOf(Completion("manchmal", "иногда"), Completion("manch", "некоторый"))
        core.completions["manch"] = manch

        vm.onWordChange("manch")
        idle()

        assertEquals(listOf("manch"), core.completed)
        assertEquals(Screen.Input("Deutsch", "manch", completions = manch), screen)
    }

    @Test
    fun `stale completions are ignored`() {
        startAtInput()
        core.completions["Obst"] = listOf(Completion("Obst", "фрукты"))
        core.completions["manc"] = listOf(Completion("manchmal", "иногда"))
        core.completions["manch"] = listOf(Completion("manch", "некоторый"))

        // A reply that arrives while a lookup runs is dropped.
        var duringLookup: Screen? = null
        core.onPreview = { duringLookup = screen }
        vm.onWordChange("Obst")
        vm.lookup()
        idle()
        assertEquals(Screen.Input("Deutsch", "Obst", busy = true), duringLookup)

        // The reply for "manc" arrives after the word became "manch": dropped.
        vm.back()
        var whenManchAsked: Screen? = null
        core.onComplete = { if (it == "manch") whenManchAsked = screen }
        vm.onWordChange("manc")
        vm.onWordChange("manch")
        idle()

        assertEquals(Screen.Input("Deutsch", "manch"), whenManchAsked)
        assertEquals(Screen.Input("Deutsch", "manch", completions = listOf(Completion("manch", "некоторый"))), screen)
    }

    @Test
    fun `picking a completion looks the word up`() {
        startAtInput("Obs")
        core.completions["Obs"] = listOf(Completion("Obst", "фрукты"))
        idle()

        vm.onCompletionPick(Completion("Obst", "фрукты"))
        idle()

        assertEquals(listOf("Obst"), core.previewed)
        assertEquals(Screen.Preview("Deutsch", "Obst", obst), screen)
    }

    @Test
    fun `picking a completion keeps the typed article`() {
        startAtInput("der Se")
        val see = Completion("See", "озеро; море", text = "der See")
        core.completions["der Se"] = listOf(see)
        core.dictionary["der See"] = listOf(Variant(derSee, preselected = true, properName = false))
        idle()

        vm.onCompletionPick(see)
        idle()

        assertEquals(listOf("der See"), core.previewed)
        assertEquals(Screen.Preview("Deutsch", "der See", derSee), screen)
    }

    @Test
    fun `back from the preview asks for completions again`() {
        startAtPreview()
        val obstRow = listOf(Completion("Obst", "фрукты"))
        core.completions["Obst"] = obstRow
        core.completed.clear()

        assertTrue(vm.back())
        idle()

        assertEquals(listOf("Obst"), core.completed)
        assertEquals(Screen.Input("Deutsch", "Obst", completions = obstRow), screen)
    }

    @Test
    fun `back from the variants asks for completions again`() {
        startAtInput("See")
        vm.lookup()
        idle()
        assertTrue(screen is Screen.Variants)
        val seeRow = listOf(Completion("See", "озеро; море"))
        core.completions["See"] = seeRow
        core.completed.clear()

        assertTrue(vm.back())
        idle()

        assertEquals(listOf("See"), core.completed)
        assertEquals(Screen.Input("Deutsch", "See", completions = seeRow), screen)
    }

    // --- variants ---

    private fun startAtVariants() {
        startAtInput("See")
        vm.lookup()
        idle()
    }

    @Test
    fun `single variant opens the preview`() {
        startAtInput("Obst")

        vm.lookup()
        idle()

        assertEquals(Screen.Preview("Deutsch", "Obst", obst), screen)
    }

    @Test
    fun `several variants open the variants screen with preselection`() {
        startAtVariants()

        assertEquals(Screen.Variants("Deutsch", "See", core.dictionary.getValue("See"), selected = setOf(0)), screen)
    }

    @Test
    fun `toggling a variant changes the selection`() {
        startAtVariants()

        vm.toggle(1)
        assertEquals(setOf(0, 1), (screen as Screen.Variants).selected)
        vm.toggle(0)
        assertEquals(setOf(1), (screen as Screen.Variants).selected)
        vm.toggle(5)
        vm.toggle(-1)
        assertEquals(setOf(1), (screen as Screen.Variants).selected)
    }

    @Test
    fun `adding variants adds each selected card`() {
        startAtVariants()
        vm.toggle(1)

        vm.add()
        assertTrue((screen as Screen.Variants).busy)
        idle()

        assertEquals(listOf("der See", "die See"), core.added.map { it.second.front })
        assertEquals(listOf("Deutsch", "Deutsch"), core.added.map { it.first })
        assertEquals(Screen.Input("Deutsch", notice = Notice("Added 2 of 2", isError = false)), screen)
    }

    @Test
    fun `adding variants reports a partial failure`() {
        startAtVariants()
        vm.toggle(1)
        core.addErrors["die See"] = Exception("\"die See\" is already in AnkiDroid")

        vm.add()
        idle()

        assertEquals(listOf("Deutsch" to derSee), core.added)
        assertEquals(
            Screen.Input(
                "Deutsch",
                "See",
                Notice("Added 1 of 2 — die See: \"die See\" is already in AnkiDroid", isError = true),
            ),
            screen,
        )
    }

    @Test
    fun `add does nothing when no variant is selected`() {
        startAtVariants()
        vm.toggle(0)

        vm.add()
        idle()

        assertTrue(core.added.isEmpty())
        assertEquals(Screen.Variants("Deutsch", "See", core.dictionary.getValue("See"), selected = emptySet()), screen)
    }

    @Test
    fun `editing a variant returns to the variants screen`() {
        startAtVariants()

        vm.editVariant(1)
        assertEquals(Screen.Editor("Deutsch", "See", dieSee, manual = false, variantIndex = 1), screen)
        vm.save("die See", "море, морская стихия", "море")

        val edited = listOf(
            Variant(derSee, preselected = true, properName = false),
            Variant(dieSee.copy(back = "море, морская стихия"), preselected = false, properName = false),
        )
        assertEquals(Screen.Variants("Deutsch", "See", edited, selected = setOf(0)), screen)

        // Cancel returns to the list unchanged.
        vm.editVariant(0)
        assertTrue(vm.back())
        assertEquals(Screen.Variants("Deutsch", "See", edited, selected = setOf(0)), screen)
    }

    // --- scan ---

    @Test
    fun `scan lists the suggestions with the fillable ones selected`() {
        start()
        vm.selectDeck("Deutsch")

        vm.chooseScan()
        assertEquals(Screen.Loading("Scanning “Deutsch”…"), screen)
        idle()

        assertEquals(listOf("Deutsch"), core.scanned)
        assertEquals(Screen.ScanList("Deutsch", core.scanItems, selected = setOf(0, 2)), screen)
    }

    @Test
    fun `back while scanning is ignored`() {
        start()
        vm.selectDeck("Deutsch")
        vm.chooseScan()

        assertTrue(vm.back())
        assertEquals(Screen.Loading("Scanning “Deutsch”…"), screen)
        idle()

        assertTrue(screen is Screen.ScanList)
    }

    @Test
    fun `an empty scan goes straight to the summary`() {
        core.scanItems = emptyList()

        startAtScanList()

        assertEquals(Screen.ScanDone("Deutsch", updated = 0, failed = 0, skipped = 0), screen)
    }

    @Test
    fun `scan failure shows Fatal`() {
        core.scanError = IOException("ankidroid: find notes: boom")

        startAtScanList()

        assertEquals(Screen.Fatal("ankidroid: find notes: boom"), screen)
    }

    @Test
    fun `toggle flips a suggestion`() {
        startAtScanList()

        vm.toggle(0)
        assertEquals(setOf(2), (screen as Screen.ScanList).selected)
        vm.toggle(0)
        assertEquals(setOf(0, 2), (screen as Screen.ScanList).selected)
    }

    @Test
    fun `skipped suggestions cannot be selected`() {
        startAtScanList()

        vm.toggle(1)
        vm.toggle(7)
        vm.toggle(-1)

        assertEquals(setOf(0, 2), (screen as Screen.ScanList).selected)
    }

    @Test
    fun `apply reports updated failed and skipped`() {
        startAtScanList()
        core.applyOutcome = ApplyOutcome(updated = 1, failed = 0)
        vm.toggle(2)

        vm.apply()
        assertTrue((screen as Screen.ScanList).busy)
        idle()

        assertEquals(listOf(setOf(0)), core.applied)
        assertEquals(Screen.ScanDone("Deutsch", updated = 1, failed = 0, skipped = 1), screen)
    }

    @Test
    fun `apply with nothing selected does nothing`() {
        startAtScanList()
        vm.toggle(0)
        vm.toggle(2)

        vm.apply()
        idle()

        assertTrue(core.applied.isEmpty())
        assertTrue(screen is Screen.ScanList)
    }

    @Test
    fun `apply failure shows Fatal`() {
        startAtScanList()
        core.applyError = IOException("boom")

        vm.apply()
        idle()

        assertEquals(Screen.Fatal("boom"), screen)
    }

    @Test
    fun `toggle while applying is ignored`() {
        startAtScanList()
        vm.apply()

        vm.toggle(0)
        idle()

        assertEquals(listOf(setOf(0, 2)), core.applied)
    }

    @Test
    fun `back from the scan list and from the summary returns to the menu`() {
        startAtScanList()
        assertTrue(vm.back())
        assertEquals(Screen.Mode("Deutsch"), screen)

        vm.chooseScan()
        idle()
        vm.apply()
        idle()
        assertTrue(vm.back())
        assertEquals(Screen.Mode("Deutsch"), screen)
    }

    private val see = ScanItem(
        "See", "der See", "Plural: die Seen", skipped = false, reason = "", choiceCount = 2, choice = 0,
    )

    @Test
    fun `ambiguous scan items start unselected`() {
        core.scanItems += see

        startAtScanList()

        assertEquals(Screen.ScanList("Deutsch", core.scanItems, selected = setOf(0, 2)), screen)
    }

    @Test
    fun `next choice replaces the scan item`() {
        core.scanItems += see
        core.scanChoices["See"] = listOf("der See" to "Plural: die Seen", "die See" to "Plural: die Seen")
        startAtScanList()

        vm.onNextChoice(3)
        idle()
        assertEquals(see.copy(front = "die See", choice = 1), (screen as Screen.ScanList).items[3])
        vm.onNextChoice(3)
        idle()
        assertEquals(see, (screen as Screen.ScanList).items[3])

        // Items without a second choice have nothing to switch to.
        vm.onNextChoice(0)
        vm.onNextChoice(1)
        idle()
        assertEquals(listOf(3, 3), core.nextChoices)
        assertEquals(setOf(0, 2), (screen as Screen.ScanList).selected)
    }

    @Test
    fun `unchecked ambiguous items count as skipped`() {
        core.scanItems += see
        startAtScanList()

        vm.apply()
        idle()

        assertEquals(Screen.ScanDone("Deutsch", updated = 2, failed = 0, skipped = 2), screen)
    }

    // --- releasing cores ---

    /** Makes the factory hand out a new Core per call and records them. */
    private fun startWithFreshCores(): MutableList<FakeCore> {
        val built = mutableListOf<FakeCore>()

        vm.start(
            coreFactory = { FakeCore().also { built += it } },
            installDictionary = { },
        )
        idle()

        return built
    }

    @Test
    fun `retry closes the core it replaces`() {
        val built = startWithFreshCores()
        built[0].scanError = IOException("boom")
        vm.selectDeck("Deutsch")
        vm.chooseScan()
        idle()

        vm.retry()
        idle()

        assertEquals(2, built.size)
        assertEquals(1, built[0].closed)
        assertEquals(0, built[1].closed)
    }

    @Test
    fun `a dictionary download closes the core it replaces`() {
        val built = startWithFreshCores()

        vm.downloadDictionary()
        idle()

        assertEquals(2, built.size)
        assertEquals(1, built[0].closed)
        assertEquals(0, built[1].closed)
    }

    @Test
    fun `a core whose decks cannot be loaded is closed`() {
        core.decksError = IOException("boom")

        start()

        assertEquals(1, core.closed)
    }

    @Test
    fun `clearing the view model closes the core`() {
        val store = ViewModelStore()
        val owned = ViewModelProvider(
            store,
            object : ViewModelProvider.Factory {
                @Suppress("UNCHECKED_CAST")
                override fun <T : ViewModel> create(modelClass: Class<T>): T = MainViewModel(io = dispatcher) as T
            },
        )[MainViewModel::class.java]
        owned.start({ core }, { })
        idle()

        store.clear()
        idle()

        assertEquals(1, core.closed)
    }

    // --- dictionary ---

    @Test
    fun `download installs the dictionary and switches to offline`() {
        start()
        vm.selectDeck("Deutsch")

        vm.downloadDictionary()
        assertEquals(DictStatus.Downloading(0), vm.dict.value)
        idle()

        assertEquals(1, installs)
        assertEquals(2, factoryCalls)
        assertEquals(DictStatus.Offline, vm.dict.value)
        assertEquals(Screen.Mode("Deutsch"), screen)
    }

    @Test
    fun `a downloaded dictionary that does not open is reported`() {
        start()
        installedFileOpens = false

        vm.downloadDictionary()
        idle()

        assertEquals(DictStatus.Failed("The downloaded dictionary could not be opened"), vm.dict.value)
    }

    @Test
    fun `download failure keeps the live dictionary`() {
        start()
        installError = IOException("HTTP 404")

        vm.downloadDictionary()
        idle()

        assertEquals(DictStatus.Failed("HTTP 404"), vm.dict.value)
        assertEquals(1, factoryCalls)
    }

    @Test
    fun `a second download while one runs is ignored`() {
        start()

        vm.downloadDictionary()
        vm.downloadDictionary()
        idle()

        assertEquals(1, installs)
    }

    @Test
    fun `download does nothing when already offline`() {
        core.offline = true
        start()

        vm.downloadDictionary()
        idle()

        assertEquals(0, installs)
    }

    @Test
    fun `an exception without a message is still shown`() {
        core.decksError = IllegalStateException()

        start()

        assertEquals(Screen.Fatal("java.lang.IllegalStateException"), screen)
    }
}
