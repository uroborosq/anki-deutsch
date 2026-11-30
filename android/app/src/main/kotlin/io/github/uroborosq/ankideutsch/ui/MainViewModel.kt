package io.github.uroborosq.ankideutsch.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.uroborosq.ankideutsch.core.Card
import io.github.uroborosq.ankideutsch.core.Core
import io.github.uroborosq.ankideutsch.core.ScanSession
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * The app's state machine: the Android counterpart of the TUI model. It turns
 * user actions into [Screen] transitions and runs every [Core] call on [io].
 *
 * Actions that do not apply to the current screen (a double tap, a tap that
 * lands after the screen changed) are ignored rather than treated as errors.
 */
class MainViewModel(private val io: CoroutineDispatcher = Dispatchers.IO) : ViewModel() {
    private val _screen = MutableStateFlow<Screen>(Screen.Loading("Starting…"))
    val screen: StateFlow<Screen> = _screen.asStateFlow()

    private val _dict = MutableStateFlow<DictStatus>(DictStatus.Live)
    val dict: StateFlow<DictStatus> = _dict.asStateFlow()

    private var coreFactory: (() -> Core)? = null
    private var installDictionary: (((Long) -> Unit) -> Unit)? = null
    private var core: Core? = null
    private var decks: List<String> = emptyList()
    private var scan: ScanSession? = null
    private var started = false
    private var scanning = false

    /**
     * Builds the Core (slow: it may open the dictionary) and loads the decks.
     * Safe to call on every resume: it does nothing once started, until a
     * failure.
     */
    fun start(coreFactory: () -> Core, installDictionary: (onProgress: (Long) -> Unit) -> Unit) {
        if (started) return

        this.coreFactory = coreFactory
        this.installDictionary = installDictionary
        load()
    }

    /** From [Screen.Fatal]: rebuild the Core and reload the decks. */
    fun retry() {
        if (_screen.value is Screen.Fatal) load()
    }

    private fun load() {
        val factory = coreFactory ?: return

        started = true
        _screen.value = Screen.Loading("Starting…")

        viewModelScope.launch {
            try {
                val (newCore, names) = withContext(io) {
                    val c = factory()
                    try {
                        c to c.decks()
                    } catch (e: Exception) {
                        release(c)
                        throw e
                    }
                }

                replaceCore(newCore)
                decks = names
                _dict.value = if (newCore.offline) DictStatus.Offline else DictStatus.Live
                _screen.value = Screen.Decks(names)
            } catch (e: Exception) {
                fail(e)
            }
        }
    }

    private fun fail(e: Exception) {
        started = false
        _screen.value = Screen.Fatal(message(e))
    }

    fun selectDeck(deck: String) {
        if (_screen.value is Screen.Decks) _screen.value = Screen.Mode(deck)
    }

    fun chooseAdd() {
        val s = _screen.value as? Screen.Mode ?: return
        _screen.value = Screen.Input(s.deck)
    }

    // --- add a word ---

    fun setWord(word: String) {
        val s = idleInput() ?: return
        _screen.value = s.copy(word = word, notice = null)
    }

    fun clear() {
        val s = idleInput() ?: return
        _screen.value = Screen.Input(s.deck)
    }

    fun lookup() {
        val s = idleInput() ?: return
        val core = core ?: return
        val lemma = s.word.trim()
        if (lemma.isEmpty()) return

        _screen.value = s.copy(notice = null, busy = true)

        viewModelScope.launch {
            val next = try {
                val card = withContext(io) { core.preview(lemma) }
                if (card != null) {
                    Screen.Preview(s.deck, s.word, card)
                } else {
                    s.copy(notice = Notice("“$lemma” was not found in the dictionary", isError = true))
                }
            } catch (e: Exception) {
                s.copy(notice = Notice(message(e), isError = true))
            }

            _screen.value = next
        }
    }

    /** A card written by hand, bypassing the dictionary. */
    fun manual() {
        val s = idleInput() ?: return
        val front = s.word.trim()
        if (front.isEmpty()) return

        _screen.value = Screen.Editor(s.deck, s.word, Card(front, back = "", tags = MANUAL_TAGS), manual = true)
    }

    fun edit() {
        val s = idlePreview() ?: return
        _screen.value = Screen.Editor(s.deck, s.word, s.card, manual = false)
    }

    fun save(front: String, back: String) {
        val s = _screen.value as? Screen.Editor ?: return
        if (front.isBlank()) return

        _screen.value = Screen.Preview(s.deck, s.word, s.card.copy(front = front.trim(), back = back))
    }

    fun add() {
        val s = idlePreview() ?: return
        val core = core ?: return

        _screen.value = s.copy(busy = true)

        viewModelScope.launch {
            _screen.value = try {
                val id = withContext(io) { core.add(s.deck, s.card) }
                Screen.Input(s.deck, notice = Notice("Added note $id", isError = false))
            } catch (e: Exception) {
                Screen.Input(s.deck, s.word, Notice(message(e), isError = true))
            }
        }
    }

    // --- scan ---

    fun chooseScan() {
        val s = _screen.value as? Screen.Mode ?: return
        val core = core ?: return

        _screen.value = Screen.Loading("Scanning “${s.deck}”…")
        scanning = true

        viewModelScope.launch {
            try {
                val session = withContext(io) { core.scan(s.deck) }
                val items = session.items

                scan = session
                _screen.value = if (items.isEmpty()) {
                    Screen.ScanDone(s.deck, updated = 0, failed = 0, skipped = 0)
                } else {
                    // Everything that can be filled in starts selected, as in the TUI.
                    Screen.ScanList(s.deck, items, items.indices.filterNot { items[it].skipped }.toSet())
                }
            } catch (e: Exception) {
                fail(e)
            } finally {
                scanning = false
            }
        }
    }

    fun toggle(index: Int) {
        val s = idleScanList() ?: return
        val item = s.items.getOrNull(index) ?: return
        if (item.skipped) return

        _screen.value = s.copy(selected = if (index in s.selected) s.selected - index else s.selected + index)
    }

    fun apply() {
        val s = idleScanList() ?: return
        val session = scan ?: return
        if (s.selected.isEmpty()) return

        _screen.value = s.copy(busy = true)

        viewModelScope.launch {
            try {
                val outcome = withContext(io) { session.apply(s.selected) }

                scan = null
                _screen.value = Screen.ScanDone(
                    s.deck,
                    updated = outcome.updated,
                    failed = outcome.failed,
                    skipped = s.items.count { it.skipped },
                )
            } catch (e: Exception) {
                fail(e)
            }
        }
    }

    // --- dictionary ---

    /** Downloads the offline dictionary, then rebuilds the Core to use it. */
    fun downloadDictionary() {
        val install = installDictionary ?: return
        val factory = coreFactory ?: return
        if (core == null) return
        if (_dict.value != DictStatus.Live && _dict.value !is DictStatus.Failed) return

        _dict.value = DictStatus.Downloading(0)

        viewModelScope.launch {
            try {
                val newCore = withContext(io) {
                    install { bytes -> _dict.value = DictStatus.Downloading(bytes) }
                    factory()
                }

                replaceCore(newCore)
                _dict.value = if (newCore.offline) {
                    DictStatus.Offline
                } else {
                    // The Core falls back to live lookups when the file is unusable.
                    DictStatus.Failed("The downloaded dictionary could not be opened")
                }
            } catch (e: Exception) {
                // The old Core (live Wiktionary) stays in use.
                _dict.value = DictStatus.Failed(message(e))
            }
        }
    }

    // --- back ---

    /**
     * Cancel / system back. Returns false when there is nothing to go back to
     * and the app should close. While a request runs it does nothing.
     */
    fun back(): Boolean {
        when (val s = _screen.value) {
            // A scan cannot be cancelled; leaving mid-way would only hide it.
            is Screen.Loading -> return scanning
            is Screen.Fatal, is Screen.Decks -> return false
            is Screen.Mode -> _screen.value = Screen.Decks(decks)
            is Screen.Input -> if (!s.busy) _screen.value = Screen.Mode(s.deck)
            is Screen.Preview -> if (!s.busy) _screen.value = Screen.Input(s.deck, s.word)
            is Screen.Editor ->
                _screen.value = if (s.manual) Screen.Input(s.deck, s.word) else Screen.Preview(s.deck, s.word, s.card)
            is Screen.ScanList -> if (!s.busy) _screen.value = Screen.Mode(s.deck)
            is Screen.ScanDone -> _screen.value = Screen.Mode(s.deck)
        }

        return true
    }

    /**
     * Every Core this view model builds is closed exactly once: when it is
     * replaced (retry, dictionary download), when it turns out unusable, or
     * when the view model goes away. Each one may hold the dictionary file
     * open, and the Go side has no finalizer to rely on.
     */
    private fun replaceCore(newCore: Core) {
        val old = core
        core = newCore
        if (old != null && old !== newCore) release(old)
    }

    private fun release(core: Core) {
        // Closing is best effort: there is nothing useful to do if it fails.
        runCatching { core.close() }
    }

    override fun onCleared() {
        core?.let(::release)
        core = null
        scan = null
    }

    private fun idleInput() = (_screen.value as? Screen.Input)?.takeUnless { it.busy }

    private fun idlePreview() = (_screen.value as? Screen.Preview)?.takeUnless { it.busy }

    private fun idleScanList() = (_screen.value as? Screen.ScanList)?.takeUnless { it.busy }

    private fun message(e: Exception): String = e.message?.takeIf { it.isNotBlank() } ?: e.toString()

    private companion object {
        const val MANUAL_TAGS = "german manual"
    }
}
