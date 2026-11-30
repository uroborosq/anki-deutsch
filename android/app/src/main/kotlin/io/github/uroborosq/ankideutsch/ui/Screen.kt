package io.github.uroborosq.ankideutsch.ui

import io.github.uroborosq.ankideutsch.core.Card
import io.github.uroborosq.ankideutsch.core.ScanItem

/** A one-line message under the word input: the result of the last action. */
data class Notice(val text: String, val isError: Boolean)

/** Where lookups come from, and the state of the offline dictionary download. */
sealed interface DictStatus {
    /** Live Wiktionary; the offline dictionary is not installed. */
    data object Live : DictStatus

    data object Offline : DictStatus

    data class Downloading(val bytes: Long) : DictStatus

    data class Failed(val message: String) : DictStatus
}

/** What the app shows. [MainViewModel] owns every transition between these. */
sealed interface Screen {
    data class Loading(val message: String) : Screen

    /** AnkiDroid or the dictionary failed; only Retry is offered. */
    data class Fatal(val message: String) : Screen

    data class Decks(val decks: List<String>) : Screen

    /** Choice between adding words to [deck] and scanning it. */
    data class Mode(val deck: String) : Screen

    data class Input(
        val deck: String,
        val word: String = "",
        val notice: Notice? = null,
        val busy: Boolean = false,
    ) : Screen

    /** [word] is what was typed, kept to refill the input on cancel. */
    data class Preview(val deck: String, val word: String, val card: Card, val busy: Boolean = false) : Screen

    /** [manual]: the card bypasses the dictionary and has no preview to return to. */
    data class Editor(val deck: String, val word: String, val card: Card, val manual: Boolean) : Screen

    /** [selected] holds indices into [items]. */
    data class ScanList(
        val deck: String,
        val items: List<ScanItem>,
        val selected: Set<Int>,
        val busy: Boolean = false,
    ) : Screen

    data class ScanDone(val deck: String, val updated: Int, val failed: Int, val skipped: Int) : Screen
}
