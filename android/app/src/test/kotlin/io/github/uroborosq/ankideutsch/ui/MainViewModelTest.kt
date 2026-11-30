package io.github.uroborosq.ankideutsch.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.ViewModelStore
import io.github.uroborosq.ankideutsch.core.ApplyOutcome
import io.github.uroborosq.ankideutsch.core.Card
import io.github.uroborosq.ankideutsch.core.Core
import io.github.uroborosq.ankideutsch.core.ScanItem
import io.github.uroborosq.ankideutsch.core.ScanSession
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

private class FakeCore : Core {
    override var offline = false
    var deckList = listOf("Default", "Deutsch")
    var decksError: Exception? = null
    val dictionary = mutableMapOf("Obst" to Card("das Obst", "фрукты", "german auto"))
    var previewError: Exception? = null
    var addError: Exception? = null
    var scanItems = listOf(
        ScanItem("Haus", "Plural: die Häuser", skipped = false, reason = ""),
        ScanItem("Xyz", "", skipped = true, reason = "not found"),
        ScanItem("lernen", "Partizip II: gelernt", skipped = false, reason = ""),
    )
    var scanError: Exception? = null
    var applyOutcome = ApplyOutcome(updated = 2, failed = 0)
    var applyError: Exception? = null

    var decksCalls = 0
    val previewed = mutableListOf<String>()
    val added = mutableListOf<Pair<String, Card>>()
    val scanned = mutableListOf<String>()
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

    override fun preview(lemma: String): Card? {
        previewed += lemma
        previewError?.let { throw it }
        return dictionary[lemma]
    }

    override fun add(deck: String, card: Card): Long {
        addError?.let { throw it }
        added += deck to card
        return 1700000000000L + added.size
    }

    override fun scan(deck: String): ScanSession {
        scanned += deck
        scanError?.let { throw it }
        return object : ScanSession {
            override val items = scanItems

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
        if (word.isNotEmpty()) vm.setWord(word)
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
        vm.setWord("   ")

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
        assertEquals(Screen.Preview("Deutsch", " Obst ", Card("das Obst", "фрукты", "german auto")), screen)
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
    fun `setWord clears the notice`() {
        startAtInput("Obts")
        vm.lookup()
        idle()

        vm.setWord("Obst")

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

        assertEquals(listOf("Deutsch" to Card("das Obst", "фрукты", "german auto")), core.added)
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
        assertEquals(Screen.Editor("Deutsch", "Obst", Card("das Obst", "фрукты", "german auto"), manual = false), screen)
        vm.save("das Obst", "фрукты, плоды")

        assertEquals(Screen.Preview("Deutsch", "Obst", Card("das Obst", "фрукты, плоды", "german auto")), screen)
    }

    @Test
    fun `save with a blank front does nothing`() {
        startAtPreview()
        vm.edit()

        vm.save("  ", "x")

        assertTrue(screen is Screen.Editor)
    }

    @Test
    fun `cancel from the editor returns to the unedited preview`() {
        startAtPreview()
        vm.edit()

        assertTrue(vm.back())

        assertEquals(Screen.Preview("Deutsch", "Obst", Card("das Obst", "фрукты", "german auto")), screen)
    }

    @Test
    fun `manual opens the editor with the word and the manual tags`() {
        startAtInput(" Quatsch ")

        vm.manual()

        assertEquals(
            Screen.Editor("Deutsch", " Quatsch ", Card("Quatsch", "", "german manual"), manual = true),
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
        vm.save("Quatsch", "ерунда")

        vm.add()
        idle()

        assertEquals(listOf("Deutsch" to Card("Quatsch", "ерунда", "german manual")), core.added)
    }

    @Test
    fun `back while a lookup runs is ignored`() {
        startAtInput("Obst")
        vm.lookup()

        assertTrue(vm.back())

        assertEquals(Screen.Input("Deutsch", "Obst", busy = true), screen)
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
