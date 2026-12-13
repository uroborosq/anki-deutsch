package io.github.uroborosq.ankideutsch.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.uroborosq.ankideutsch.core.Card
import io.github.uroborosq.ankideutsch.core.Completion
import io.github.uroborosq.ankideutsch.core.Core
import io.github.uroborosq.ankideutsch.core.ScanSession
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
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

    /** The variants list that an [Screen.Editor] with a variantIndex returns to. */
    private var variantsInEdit: Screen.Variants? = null

    /** A scan session is not safe for concurrent use, and [io] may run calls in parallel. */
    private val scanLock = Mutex()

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

    /** The typed word changed: keep it and ask the core for typing suggestions. */
    fun onWordChange(word: String) {
        val s = idleInput() ?: return
        // The old suggestions stay until the new ones arrive, so the rows do not flicker.
        _screen.value = s.copy(
            word = word,
            notice = null,
            completions = if (word.isBlank()) emptyList() else s.completions,
        )
        if (word.isBlank()) return

        requestCompletions(word)
    }

    /** Back on the input with [word] restored, asking again for its suggestions (as the TUI does). */
    private fun returnToInput(deck: String, word: String) {
        _screen.value = Screen.Input(deck, word)
        if (word.isNotBlank()) requestCompletions(word)
    }

    /** Asks the core for suggestions for [word]; they land only if [word] is still typed. */
    private fun requestCompletions(word: String) {
        val core = core ?: return
        viewModelScope.launch {
            val completions = try {
                withContext(io) { core.complete(word) }
            } catch (e: Exception) {
                // Suggestions are a convenience: a failure must not interrupt typing.
                emptyList()
            }

            // A reply for a word that is no longer typed, or that lands during a lookup, is stale.
            val now = idleInput() ?: return@launch
            if (now.word == word) _screen.value = now.copy(completions = completions)
        }
    }

    /** A tapped suggestion: it replaces the word and is looked up at once. */
    fun onCompletionPick(completion: Completion) {
        val s = idleInput() ?: return
        // Text keeps the typed article or "sich", so it still narrows the homographs.
        _screen.value = s.copy(word = completion.text, notice = null, completions = emptyList())
        lookup()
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
                val variants = withContext(io) { core.preview(lemma) }
                when (variants.size) {
                    0 -> s.copy(notice = Notice("“$lemma” was not found in the dictionary", isError = true))
                    1 -> Screen.Preview(s.deck, s.word, variants[0].card)
                    else -> Screen.Variants(
                        s.deck,
                        s.word,
                        variants,
                        selected = variants.indices.filter { variants[it].preselected }.toSet(),
                    )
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

        _screen.value = Screen.Editor(s.deck, s.word, Card(front, back = "", translation = "", tags = MANUAL_TAGS), manual = true)
    }

    fun edit() {
        val s = idlePreview() ?: return
        _screen.value = Screen.Editor(s.deck, s.word, s.card, manual = false)
    }

    /** Opens the editor on row [index] of the variants; saving or cancelling returns to them. */
    fun editVariant(index: Int) {
        val s = idleVariants() ?: return
        val variant = s.variants.getOrNull(index) ?: return

        variantsInEdit = s
        _screen.value = Screen.Editor(s.deck, s.word, variant.card, manual = false, variantIndex = index)
    }

    /**
     * A hand-written Back is the translation itself, so on a manual card it
     * doubles as the reverse question unless a different [translation] was
     * typed. A dictionary card left without one stays without a reverse card.
     * On a hand-written card a [translation] left as it was, when it was such
     * a copy of the Back, follows the new Back: fixing a typo there fixes the
     * reverse question. A dictionary card's translation is never rewritten.
     */
    fun save(front: String, back: String, translation: String) {
        val s = _screen.value as? Screen.Editor ?: return
        if (front.isBlank()) return

        val typed = translation.trim()
        val reverse = when {
            typed.isEmpty() -> if (s.manual) back else ""
            s.card.tags == MANUAL_TAGS && typed == s.card.translation && typed == s.card.back -> back
            else -> typed
        }
        val card = s.card.copy(front = front.trim(), back = back, translation = reverse)
        val variants = variantsInEdit
        _screen.value = if (s.variantIndex != null && variants != null) {
            val edited = variants.variants.mapIndexed { i, v -> if (i == s.variantIndex) v.copy(card = card) else v }
            variants.copy(variants = edited)
        } else {
            Screen.Preview(s.deck, s.word, card)
        }
    }

    /** Adds the previewed card, or every selected variant. */
    fun add() {
        idleVariants()?.let {
            addVariants(it)
            return
        }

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

    private fun addVariants(s: Screen.Variants) {
        val core = core ?: return
        val cards = s.selected.sorted().map { s.variants[it].card }
        if (cards.isEmpty()) return

        _screen.value = s.copy(busy = true)

        viewModelScope.launch {
            // One by one: a card that fails (a duplicate) does not undo the others.
            val failures = withContext(io) {
                cards.mapNotNull { card ->
                    try {
                        core.add(s.deck, card)
                        null
                    } catch (e: Exception) {
                        "${card.front}: ${message(e)}"
                    }
                }
            }

            val summary = "Added ${cards.size - failures.size} of ${cards.size}"
            _screen.value = if (failures.isEmpty()) {
                Screen.Input(s.deck, notice = Notice(summary, isError = false))
            } else {
                Screen.Input(s.deck, s.word, Notice("$summary — ${failures.joinToString("; ")}", isError = true))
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
                val items = session.items.toList()

                scan = session
                _screen.value = if (items.isEmpty()) {
                    Screen.ScanDone(s.deck, updated = 0, failed = 0, skipped = 0)
                } else {
                    // What can be filled in unambiguously starts selected, as in
                    // the TUI; an ambiguous item waits for the user's choice.
                    val ready = items.indices.filter { !items[it].skipped && !items[it].ambiguous }
                    Screen.ScanList(s.deck, items, ready.toSet())
                }
            } catch (e: Exception) {
                fail(e)
            } finally {
                scanning = false
            }
        }
    }

    /** Ticks or unticks row [index] of the variants or of the scan list. */
    fun toggle(index: Int) {
        idleVariants()?.let { s ->
            if (index in s.variants.indices) _screen.value = s.copy(selected = s.selected.flip(index))
            return
        }

        val s = idleScanList() ?: return
        val item = s.items.getOrNull(index) ?: return
        if (item.skipped) return

        _screen.value = s.copy(selected = s.selected.flip(index))
    }

    /** Switches an ambiguous scan item to its next choice. */
    fun onNextChoice(index: Int) {
        val s = idleScanList() ?: return
        val session = scan ?: return
        val item = s.items.getOrNull(index) ?: return
        if (!item.ambiguous) return

        viewModelScope.launch {
            try {
                val next = scanLock.withLock { withContext(io) { session.nextChoice(index) } }

                val now = _screen.value as? Screen.ScanList ?: return@launch
                if (scan === session) {
                    _screen.value = now.copy(items = now.items.toMutableList().also { it[index] = next })
                }
            } catch (e: Exception) {
                fail(e)
            }
        }
    }

    fun apply() {
        val s = idleScanList() ?: return
        val session = scan ?: return
        if (s.selected.isEmpty()) return

        _screen.value = s.copy(busy = true)

        viewModelScope.launch {
            try {
                val outcome = scanLock.withLock { withContext(io) { session.apply(s.selected) } }
                // Ambiguous items left unticked were not filled in either.
                val unchosen = s.items.indices.count { s.items[it].ambiguous && it !in s.selected }

                scan = null
                _screen.value = Screen.ScanDone(
                    s.deck,
                    updated = outcome.updated,
                    failed = outcome.failed,
                    skipped = s.items.count { it.skipped } + unchosen,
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
            is Screen.Preview -> if (!s.busy) returnToInput(s.deck, s.word)
            is Screen.Variants -> if (!s.busy) returnToInput(s.deck, s.word)
            is Screen.Editor -> when {
                s.manual -> returnToInput(s.deck, s.word)
                s.variantIndex != null -> _screen.value = variantsInEdit ?: Screen.Input(s.deck, s.word)
                else -> _screen.value = Screen.Preview(s.deck, s.word, s.card)
            }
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

    private fun idleVariants() = (_screen.value as? Screen.Variants)?.takeUnless { it.busy }

    private fun idleScanList() = (_screen.value as? Screen.ScanList)?.takeUnless { it.busy }

    private fun Set<Int>.flip(index: Int) = if (index in this) this - index else this + index

    private fun message(e: Exception): String = e.message?.takeIf { it.isNotBlank() } ?: e.toString()

    private companion object {
        const val MANUAL_TAGS = "german manual"
    }
}
