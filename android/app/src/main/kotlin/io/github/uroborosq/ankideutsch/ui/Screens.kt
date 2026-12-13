package io.github.uroborosq.ankideutsch.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.uroborosq.ankideutsch.core.Card as NoteCard
import io.github.uroborosq.ankideutsch.core.Completion

/** Renders [screen]; every user action goes to [actions]. */
@Composable
fun AppScreen(screen: Screen, dict: DictStatus, actions: MainViewModel) {
    when (screen) {
        is Screen.Loading -> Message(progress = true, text = screen.message)
        is Screen.Fatal -> Message(text = screen.message, isError = true) {
            Button(onClick = actions::retry) { Text("Retry") }
        }
        is Screen.Decks -> DecksScreen(screen, actions)
        is Screen.Mode -> ModeScreen(screen, dict, actions)
        is Screen.Input -> InputScreen(screen, actions)
        is Screen.Preview -> PreviewScreen(screen, actions)
        is Screen.Variants -> VariantsScreen(screen, actions)
        is Screen.Editor -> EditorScreen(screen, actions)
        is Screen.ScanList -> ScanListScreen(screen, actions)
        is Screen.ScanDone -> ScanDoneScreen(screen, actions)
    }
}

/** A centered message with optional actions: loading, failures, setup steps. */
@Composable
fun Message(
    text: String,
    progress: Boolean = false,
    isError: Boolean = false,
    actions: @Composable ColumnScope.() -> Unit = {},
) {
    Column(
        modifier = Modifier.fillMaxSize().safeDrawingPadding().padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        if (progress) CircularProgressIndicator()
        Text(
            text,
            style = MaterialTheme.typography.bodyLarge,
            color = if (isError) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface,
        )
        actions()
    }
}

/** Title, scrolling or filling content, and a row of buttons pinned to the bottom. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Page(
    title: String,
    subtitle: String? = null,
    buttons: @Composable () -> Unit,
    content: @Composable ColumnScope.() -> Unit,
) {
    Column(modifier = Modifier.fillMaxSize().safeDrawingPadding().padding(horizontal = 16.dp, vertical = 12.dp)) {
        Text(title, style = MaterialTheme.typography.headlineSmall)
        if (subtitle != null) {
            Text(
                subtitle,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Spacer(Modifier.height(12.dp))
        Column(modifier = Modifier.weight(1f).fillMaxWidth(), content = content)
        Spacer(Modifier.height(8.dp))
        FlowRow(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) { buttons() }
    }
}

/** A full-width tappable list row. */
@Composable
private fun ListRow(text: String, onClick: () -> Unit) {
    Text(
        text,
        style = MaterialTheme.typography.titleMedium,
        modifier = Modifier.fillMaxWidth().clickable(onClick = onClick).padding(vertical = 16.dp, horizontal = 4.dp),
    )
    HorizontalDivider()
}

@Composable
private fun DecksScreen(screen: Screen.Decks, actions: MainViewModel) {
    Page(title = "Choose a deck", buttons = {}) {
        if (screen.decks.isEmpty()) {
            Text("AnkiDroid has no decks yet.")
        }
        LazyColumn(Modifier.fillMaxSize()) {
            itemsIndexed(screen.decks) { _, deck -> ListRow(deck) { actions.selectDeck(deck) } }
        }
    }
}

@Composable
private fun ModeScreen(screen: Screen.Mode, dict: DictStatus, actions: MainViewModel) {
    Page(
        title = screen.deck,
        buttons = { OutlinedButton(onClick = { actions.back() }) { Text("Back") } },
    ) {
        ListRow("Add a word", actions::chooseAdd)
        ListRow("Scan the deck", actions::chooseScan)
        Spacer(Modifier.weight(1f))
        DictionaryLine(dict, actions::downloadDictionary)
    }
}

@Composable
private fun DictionaryLine(dict: DictStatus, download: () -> Unit) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant

    when (dict) {
        DictStatus.Offline -> Text("Dictionary: offline", color = muted)
        DictStatus.Live -> {
            Text("Dictionary: live Wiktionary (needs internet)", color = muted)
            TextButton(onClick = download) { Text("Download offline dictionary") }
        }
        is DictStatus.Downloading -> {
            Text("Downloading dictionary… ${dict.bytes / (1024 * 1024)} MB", color = muted)
            LinearProgressIndicator(Modifier.fillMaxWidth().padding(top = 8.dp))
        }
        is DictStatus.Failed -> {
            Text("Dictionary download failed: ${dict.message}", color = MaterialTheme.colorScheme.error)
            TextButton(onClick = download) { Text("Retry download") }
        }
    }
}

@Composable
private fun InputScreen(screen: Screen.Input, actions: MainViewModel) {
    val focus = remember { FocusRequester() }
    LaunchedEffect(Unit) { focus.requestFocus() }

    Page(
        title = "Add a word",
        subtitle = screen.deck,
        buttons = {
            Button(onClick = actions::lookup, enabled = !screen.busy) { Text("Lookup") }
            OutlinedButton(onClick = actions::manual, enabled = !screen.busy) { Text("Manual") }
            OutlinedButton(onClick = actions::clear, enabled = !screen.busy) { Text("Clear") }
            OutlinedButton(onClick = { actions.back() }, enabled = !screen.busy) { Text("Back") }
        },
    ) {
        OutlinedTextField(
            value = screen.word,
            onValueChange = actions::onWordChange,
            label = { Text("German word") },
            singleLine = true,
            // Read-only rather than disabled while a lookup runs: a disabled
            // field drops focus, and the keyboard would be gone when a failed
            // lookup returns here to let the user fix a typo.
            readOnly = screen.busy,
            keyboardOptions = KeyboardOptions(
                // German nouns are capitalized: do not let the keyboard decide.
                capitalization = KeyboardCapitalization.None,
                imeAction = ImeAction.Search,
            ),
            keyboardActions = KeyboardActions(onSearch = { actions.lookup() }),
            modifier = Modifier.fillMaxWidth().focusRequester(focus),
        )
        if (screen.completions.isNotEmpty()) {
            // Scrolls rather than pushing the notice off screen when the keyboard is up.
            Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState())) {
                screen.completions.forEach { completion ->
                    CompletionRow(completion, enabled = !screen.busy) { actions.onCompletionPick(completion) }
                }
            }
        }
        Spacer(Modifier.height(12.dp))
        if (screen.busy) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
                Text("Looking up…")
            }
        }
        screen.notice?.let {
            Text(
                it.text,
                color = if (it.isError) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary,
            )
        }
    }
}

/** A typing suggestion under the word input: the spelling and a short translation. */
@Composable
private fun CompletionRow(completion: Completion, enabled: Boolean, onClick: () -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(enabled = enabled, onClick = onClick)
            .padding(vertical = 10.dp, horizontal = 4.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(completion.lemma, style = MaterialTheme.typography.titleMedium)
        Text(
            completion.gloss,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
    }
    HorizontalDivider()
}

@Composable
private fun CardView(card: NoteCard) {
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp).verticalScroll(rememberScrollState())) {
            Text(card.front, style = MaterialTheme.typography.headlineMedium)
            HorizontalDivider(Modifier.padding(vertical = 12.dp))
            Text(card.back.ifEmpty { "(empty)" }, style = MaterialTheme.typography.bodyLarge)
            Spacer(Modifier.height(12.dp))
            // The question of the reverse card; a dash when there will be none.
            Text("Reverse: " + card.translation.ifEmpty { "—" }, style = MaterialTheme.typography.bodyMedium)
            Spacer(Modifier.height(12.dp))
            Text(
                card.tags,
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun PreviewScreen(screen: Screen.Preview, actions: MainViewModel) {
    Page(
        title = "Preview",
        subtitle = screen.deck,
        buttons = {
            Button(onClick = actions::add, enabled = !screen.busy) { Text("Add") }
            OutlinedButton(onClick = actions::edit, enabled = !screen.busy) { Text("Edit") }
            OutlinedButton(onClick = { actions.back() }, enabled = !screen.busy) { Text("Cancel") }
        },
    ) {
        CardView(screen.card)
        if (screen.busy) {
            LinearProgressIndicator(Modifier.fillMaxWidth().padding(top = 12.dp))
        }
    }
}

@Composable
private fun VariantsScreen(screen: Screen.Variants, actions: MainViewModel) {
    Page(
        title = "${screen.word.trim()} — ${screen.variants.size} variants",
        subtitle = screen.deck,
        buttons = {
            Button(onClick = actions::add, enabled = !screen.busy && screen.selected.isNotEmpty()) {
                Text("Add (${screen.selected.size})")
            }
            OutlinedButton(onClick = { actions.back() }, enabled = !screen.busy) { Text("Cancel") }
        },
    ) {
        if (screen.busy) {
            LinearProgressIndicator(Modifier.fillMaxWidth().padding(bottom = 8.dp))
        }
        LazyColumn(Modifier.fillMaxSize()) {
            itemsIndexed(screen.variants) { index, variant ->
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(enabled = !screen.busy) { actions.toggle(index) }
                        .padding(vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Checkbox(
                        checked = index in screen.selected,
                        onCheckedChange = { actions.toggle(index) },
                        enabled = !screen.busy,
                    )
                    Column(Modifier.weight(1f)) {
                        // A proper name is marked as in the TUI: "Liebe (name)".
                        Text(
                            if (variant.properName) "${variant.card.front} (name)" else variant.card.front,
                            style = MaterialTheme.typography.titleMedium,
                        )
                        Text(
                            variant.card.back.ifEmpty { "(empty)" },
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 4,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    TextButton(onClick = { actions.editVariant(index) }, enabled = !screen.busy) { Text("Edit") }
                }
                HorizontalDivider()
            }
        }
    }
}

@Composable
private fun EditorScreen(screen: Screen.Editor, actions: MainViewModel) {
    var front by rememberSaveable(screen.card) { mutableStateOf(screen.card.front) }
    var back by rememberSaveable(screen.card) { mutableStateOf(screen.card.back) }
    var translation by rememberSaveable(screen.card) { mutableStateOf(screen.card.translation) }
    val backFocus = remember { FocusRequester() }

    // A manual card already has its Front: start typing the translation.
    LaunchedEffect(Unit) { if (screen.manual) backFocus.requestFocus() }

    Page(
        title = if (screen.manual) "Manual card" else "Edit card",
        subtitle = screen.deck,
        buttons = {
            Button(onClick = { actions.save(front, back, translation) }, enabled = front.isNotBlank()) { Text("Save") }
            OutlinedButton(onClick = { actions.back() }) { Text("Cancel") }
        },
    ) {
        OutlinedTextField(
            value = front,
            onValueChange = { front = it },
            label = { Text("Front") },
            singleLine = true,
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next),
            keyboardActions = KeyboardActions(onNext = { backFocus.requestFocus() }),
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(12.dp))
        OutlinedTextField(
            value = back,
            onValueChange = { back = it },
            label = { Text("Back") },
            modifier = Modifier.fillMaxWidth().weight(1f).focusRequester(backFocus),
        )
        Spacer(Modifier.height(12.dp))
        OutlinedTextField(
            value = translation,
            onValueChange = { translation = it },
            label = { Text("Translation") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
    }
}

@Composable
private fun ScanListScreen(screen: Screen.ScanList, actions: MainViewModel) {
    Page(
        title = "Suggestions",
        subtitle = "${screen.deck} · ${screen.items.size} incomplete",
        buttons = {
            Button(onClick = actions::apply, enabled = !screen.busy && screen.selected.isNotEmpty()) {
                Text("Apply (${screen.selected.size})")
            }
            OutlinedButton(onClick = { actions.back() }, enabled = !screen.busy) { Text("Back") }
        },
    ) {
        if (screen.busy) {
            LinearProgressIndicator(Modifier.fillMaxWidth().padding(bottom = 8.dp))
        }
        LazyColumn(Modifier.fillMaxSize()) {
            itemsIndexed(screen.items) { index, item ->
                val enabled = !item.skipped && !screen.busy
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(enabled = enabled) { actions.toggle(index) }
                        .padding(vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Checkbox(
                        checked = index in screen.selected,
                        onCheckedChange = { actions.toggle(index) },
                        enabled = enabled,
                    )
                    Column(Modifier.weight(1f)) {
                        Text(item.lemma, style = MaterialTheme.typography.titleMedium)
                        if (item.ambiguous) {
                            // Which choice is active, so it is visible what Apply writes.
                            Text(
                                "${item.choice + 1}/${item.choiceCount}  ${item.front}",
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.tertiary,
                            )
                        }
                        Text(
                            if (item.skipped) item.reason.ifEmpty { "skipped" } else item.preview,
                            style = MaterialTheme.typography.bodyMedium,
                            color = if (item.skipped) {
                                MaterialTheme.colorScheme.error
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            },
                            maxLines = 4,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    if (item.ambiguous) {
                        TextButton(onClick = { actions.onNextChoice(index) }, enabled = !screen.busy) {
                            Text("Variant")
                        }
                    }
                }
                HorizontalDivider()
            }
        }
    }
}

@Composable
private fun ScanDoneScreen(screen: Screen.ScanDone, actions: MainViewModel) {
    Page(
        title = "Scan finished",
        subtitle = screen.deck,
        buttons = { Button(onClick = { actions.back() }) { Text("Menu") } },
    ) {
        if (screen.updated == 0 && screen.failed == 0 && screen.skipped == 0) {
            Text("Nothing to fill in: every card in this deck is complete.")
        } else {
            Text("Updated: ${screen.updated}", color = MaterialTheme.colorScheme.primary)
            Text(
                "Failed: ${screen.failed}",
                color = if (screen.failed > 0) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface,
            )
            Text("Skipped (not found or not chosen): ${screen.skipped}")
        }
    }
}

/** App-wide surface so text gets the theme's content color. */
@Composable
fun AppSurface(content: @Composable () -> Unit) {
    Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Box(Modifier.fillMaxSize()) { content() }
    }
}
