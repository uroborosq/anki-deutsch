# Android App (Kotlin/Compose) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A native Android app in `android/` that drives the existing Go core (`mobile/`, bound with gomobile) to add German words to AnkiDroid and to scan a deck for incomplete notes.

**Architecture:** One Gradle module `android/app`. Kotlin implements the Go `Bridge` on top of AnkiDroid's ContentProvider; all AnkiDroid access sits behind a small `AnkiStore` interface so the bridge logic is JVM-testable with a fake. The UI is a single Activity with a `MainViewModel` state machine (pure Kotlin, tested against a fake `Core`) rendered by Jetpack Compose; the Go `App` is hidden behind the `Core` interface.

**Tech Stack:** Kotlin 2.4.21 (AGP built-in Kotlin), AGP 9.5.3, system Gradle 9.9 (Arch `gradle` package, no wrapper), JDK 21, Compose BOM 2026.11.01 + Material 3, kotlinx-coroutines 1.11.0, AnkiDroid API `com.github.ankidroid:Anki-Android:api-v1.1.0` (JitPack), JUnit 4, gomobile `.aar` from `task mobile:aar`.

**Spec:** `docs/implementation-plan.md` §7 "Kotlin-приложение" and `docs/functional-spec.md` "Android-версия" (plus "Поведение интерфейса (TUI)" and "Формат карточки", which the Android screens mirror).

## Global Constraints

- SDK is the Arch-packaged one: `ANDROID_HOME=/opt/android-sdk` (root-owned, platform `android-37.0`, build-tools `37.0.0`), `ANDROID_NDK_HOME=/opt/android-ndk`. The build must not try to download SDK components: pin `compileSdk` 37 and `buildToolsVersion "37.0.0"`.
- Gradle runs on JDK 21: every Gradle invocation sets `JAVA_HOME=/usr/lib/jvm/java-21-openjdk` (the system default is JDK 27).
- `minSdk` 24 (matches `-androidapi 24` in `task mobile:aar`), `targetSdk` 37.
- `applicationId` / namespace / Kotlin package: `io.github.uroborosq.ankideutsch`. Go bindings live in Java package `ankideutsch.mobile`.
- Do not change the Go API in `mobile/`; if a change proves unavoidable, run `task mobile:check` and `task test`.
- Note type: fields are addressed by the names `Front` and `Back`; tags are `german auto` (from the dictionary, set by Go) and `german manual` (manual cards).
- All `Core` calls block: call them only on the injected IO dispatcher, never on the main thread.
- UI copy is English, with the TUI's button labels: `Lookup`, `Manual`, `Clear`, `Back`, `Add`, `Edit`, `Cancel`, `Save`, `Apply (N)`, `Menu`.
- Permissions: `android.permission.INTERNET`, `com.ichi2.anki.permission.READ_WRITE_DATABASE` (runtime request).
- Docs stay in sync (CLAUDE.md rule): behavior or structure changes update `docs/implementation-plan.md`, `docs/functional-spec.md`, `README.md`, `CLAUDE.md` in the same task.
- Commit messages: imperative sentence subject like the existing history; multi-line via repeated `-m`; end with `Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>`.

## Review Focus

1. Deck names containing `"`, `\`, `::` or spaces — `findNotes` must still search exactly that deck (Task 2 test `deckQuery escapes quotes and backslashes`).
2. Notes whose note type has no `Front`/`Back` field (cloze, localized "Basic") — scan must skip them instead of proposing updates that fail (Task 3 test `findNotes skips notes without Front and Back`).
3. A note field containing the separator-adjacent edge cases: empty trailing fields must survive an update of another field (Task 2 test `splitFields keeps trailing empty fields`, Task 3 test `updateField keeps the other fields`).
4. Dictionary download interrupted or answered with a non-gzip body — no partial `de-compact.sqlite` may remain, or the next start would load a truncated dictionary (Task 6 tests).
5. AnkiDroid missing, or permission denied / revoked while the app runs — a clear screen with an action, not a crash (Task 7 test `core failure while loading decks shows Fatal`; Task 8 access gating, checked on a device).

---

## File Structure

```
android/
  settings.gradle.kts            repositories (google, mavenCentral, jitpack), module list
  build.gradle.kts               plugin versions
  gradle.properties              AndroidX + JVM args
  .gitignore                     build outputs, app/libs/*.aar, local.properties
  app/build.gradle.kts
  app/libs/ankideutsch.aar       copied from bin/ by `task android:aar` (git-ignored)
  app/src/main/AndroidManifest.xml
  app/src/main/res/values/{strings,themes}.xml, res/drawable/ic_launcher.xml
  app/src/main/kotlin/io/github/uroborosq/ankideutsch/
    anki/Fields.kt               pure helpers: FLDS split/join, search query, JSON, field placement
    anki/AnkiStore.kt            AnkiStore interface + NoteRow
    anki/AnkiDroidBridge.kt      Go-Bridge logic over AnkiStore
    anki/ContentProviderStore.kt AnkiStore on AddContentApi + ContentResolver
    core/Core.kt                 Core, ScanSession, Card, ScanItem, ApplyOutcome
    core/GoCore.kt               Core over ankideutsch.mobile.App
    dict/DictionaryDownloader.kt gunzip-download to a file, atomically
    ui/Screen.kt                 Screen, Notice, DictStatus
    ui/MainViewModel.kt          state machine
    ui/Screens.kt                composables
    MainActivity.kt              access gating + wiring
  app/src/test/kotlin/io/github/uroborosq/ankideutsch/...   JVM unit tests
```

All Gradle commands below are run as `JAVA_HOME=/usr/lib/jvm/java-21-openjdk ANDROID_HOME=/opt/android-sdk gradle -p android <task>`; abbreviated `G <task>`.

---

### Task 1: Gradle project that builds a debug APK with the Go library linked

**Files:**
- Create: `android/settings.gradle.kts`, `android/build.gradle.kts`, `android/gradle.properties`, `android/.gitignore`, `android/app/build.gradle.kts`, `android/app/src/main/AndroidManifest.xml`, `android/app/src/main/res/values/strings.xml`, `android/app/src/main/res/values/themes.xml`, `android/app/src/main/res/drawable/ic_launcher.xml`, `android/app/src/main/kotlin/io/github/uroborosq/ankideutsch/MainActivity.kt`
- Modify: `Taskfile.yml` (add `android:aar`, `android:test`, `android:apk`)

**Interfaces:**
- Produces: tasks `task android:aar` (deps `mobile:aar`, copies `bin/ankideutsch.aar` to `android/app/libs/`), `task android:test` (`G :app:testDebugUnitTest`), `task android:apk` (deps `android:aar`; `G :app:assembleDebug`). Dependencies available to later tasks: Compose (ui, material3, foundation, ui-tooling-preview), `androidx.activity:activity-compose:1.13.0`, `androidx.lifecycle:lifecycle-viewmodel-compose:2.11.1`, coroutines-android 1.11.0; test: `junit:junit:4.13.2`, `kotlinx-coroutines-test:1.11.0`, `org.json:json:20240303`.

This task is build configuration (TDD exception: configuration files); its gate is the build.

- [ ] **Step 1:** Write the Gradle files. `settings.gradle.kts`: `pluginManagement` and `dependencyResolutionManagement` (`FAIL_ON_PROJECT_REPOS`) with `google()`, `mavenCentral()`, and — dependencies only — `maven("https://jitpack.io") { content { includeGroup("com.github.ankidroid") } }`; `rootProject.name = "anki-deutsch"`; `include(":app")`. Root `build.gradle.kts`: `com.android.application` 9.5.3 and `org.jetbrains.kotlin.plugin.compose` 2.4.21, both `apply false`. `app/build.gradle.kts`: constraints from Global Constraints, `versionCode 1`, `versionName "0.1.0"`, `buildFeatures { compose = true }`, Java 17 source/target, `implementation(files("libs/ankideutsch.aar"))`, `implementation("com.github.ankidroid:Anki-Android:api-v1.1.0")`, the dependencies listed under Produces.
- [ ] **Step 2:** Manifest: the two permissions; `<queries>` with `<package android:name="com.ichi2.anki"/>` and `<provider android:authorities="com.ichi2.anki.flashcards"/>` (Android 11+ package visibility); one exported launcher activity `.MainActivity`, `android:windowSoftInputMode="adjustResize"`; app label `Anki Deutsch`; theme `Theme.AnkiDeutsch` (parent `android:Theme.Material.Light.NoActionBar`); icon `@drawable/ic_launcher` (a simple vector).
- [ ] **Step 3:** `MainActivity`: `ComponentActivity` whose `setContent` shows `Text("Anki Deutsch")` inside `MaterialTheme` (replaced in Task 8).
- [ ] **Step 4:** Add the three Taskfile tasks.
- [ ] **Step 5:** Run `task android:apk`. Expected: `BUILD SUCCESSFUL`, and `unzip -l android/app/build/outputs/apk/debug/app-debug.apk | grep libgojni.so` lists four ABIs. If AGP rejects the packaged SDK layout (`android-37.0` directory, missing licenses) or Gradle 9.9, rule on the smallest fix and ledger it.
- [ ] **Step 6:** Run `task android:test`. Expected: `BUILD SUCCESSFUL` (no tests yet).
- [ ] **Step 7:** Commit `Add the Android Gradle project skeleton`.

### Task 2: Pure AnkiDroid data helpers

**Files:**
- Create: `android/app/src/main/kotlin/io/github/uroborosq/ankideutsch/anki/Fields.kt`
- Test: `android/app/src/test/kotlin/io/github/uroborosq/ankideutsch/anki/FieldsTest.kt`

**Interfaces:**
- Produces (top-level functions in package `…ankideutsch.anki`):
  - `const val FRONT = "Front"`, `const val BACK = "Back"`
  - `fun splitFields(flds: String): List<String>` — split on `\u001f`, keeping empty fields
  - `fun joinFields(fields: List<String>): String`
  - `fun splitTags(tags: String): List<String>` — whitespace-separated, no empties
  - `fun deckQuery(deck: String): String` — Anki search `deck:"…"`, escaping `\` then `"` with a backslash
  - `fun placeFields(fieldNames: List<String>, front: String, back: String): List<String>?` — a list as long as `fieldNames`, empty except at the `Front`/`Back` positions; `null` when either name is absent
  - `fun replaceField(fieldNames: List<String>, fields: List<String>, field: String, value: String): List<String>?` — copy of `fields` padded with `""` to `fieldNames.size`, with `field` replaced; `null` when `field` is not in `fieldNames`
  - `fun encodeStrings(items: List<String>): String` — JSON array
  - `data class NoteJson(val id: Long, val front: String, val back: String, val tags: List<String>)`
  - `fun encodeNotes(notes: List<NoteJson>): String` — JSON array of `{"id","front","back","tags"}` (the shape `internal/flashcard/ankidroid` decodes)

- [ ] **Step 1: Write the failing tests** (`FieldsTest`), parsing JSON results back with `org.json` to assert:

```kotlin
@Test fun `splitFields keeps trailing empty fields`() =
    assertEquals(listOf("das Obst", "", ""), splitFields("das Obst\u001f\u001f"))
@Test fun `joinFields round-trips splitFields`() =
    assertEquals("a\u001f\u001fb", joinFields(splitFields("a\u001f\u001fb")))
@Test fun `splitTags drops blanks`() = assertEquals(listOf("german", "auto"), splitTags(" german  auto "))
@Test fun `splitTags of blank is empty`() = assertEquals(emptyList<String>(), splitTags(" "))
@Test fun `deckQuery quotes the deck`() = assertEquals("deck:\"Deutsch::A1\"", deckQuery("Deutsch::A1"))
@Test fun `deckQuery escapes quotes and backslashes`() =
    assertEquals("deck:\"a\\\"b\\\\c\"", deckQuery("a\"b\\c"))
@Test fun `placeFields puts values at the named positions`() =
    assertEquals(listOf("", "w", "t"), placeFields(listOf("Extra", "Front", "Back"), "w", "t"))
@Test fun `placeFields is null without Back`() = assertNull(placeFields(listOf("Front", "Text"), "w", "t"))
@Test fun `replaceField replaces one field and pads`() =
    assertEquals(listOf("w", "new"), replaceField(listOf("Front", "Back"), listOf("w"), "Back", "new"))
@Test fun `replaceField is null for an unknown field`() =
    assertNull(replaceField(listOf("Front", "Back"), listOf("w", ""), "Text", "x"))
@Test fun `encodeNotes writes the bridge shape`()   // id 7, front "das \"Obst\"", back "", tags [german] -> parsed back equal
@Test fun `encodeStrings escapes`()                 // ["a\"b", "ü"] -> parsed back equal
```

- [ ] **Step 2:** Run `G :app:testDebugUnitTest --tests '*FieldsTest'`. Expected: compilation fails with unresolved references (`splitFields`, …).
- [ ] **Step 3:** Implement `Fields.kt` (JSON via `org.json.JSONArray`/`JSONObject`).
- [ ] **Step 4:** Run the same command. Expected: PASS, 12 tests.
- [ ] **Step 5:** Commit `Add AnkiDroid field and JSON helpers`.

### Task 3: Bridge logic over an AnkiStore

**Files:**
- Create: `…/anki/AnkiStore.kt`, `…/anki/AnkiDroidBridge.kt`
- Test: `…/anki/AnkiDroidBridgeTest.kt` (with an in-file `FakeStore`)

**Interfaces:**
- Consumes: Task 2 helpers.
- Produces:

```kotlin
data class NoteRow(val id: Long, val modelId: Long, val fields: List<String>, val tags: List<String>)

/** AnkiDroid access; every method may throw (SecurityException, IllegalStateException). */
interface AnkiStore {
    fun decks(): Map<Long, String>                 // id -> full name
    fun models(): Map<Long, String>                // id -> name
    fun fieldNames(modelId: Long): List<String>?   // null: unknown model
    fun addBasicModel(name: String): Long          // creates a Front/Back note type
    fun hasDuplicate(modelId: Long, firstField: String): Boolean
    fun addNote(modelId: Long, deckId: Long, fields: List<String>, tags: List<String>): Long
    fun findNotes(search: String): List<NoteRow>
    fun note(id: Long): NoteRow?
    fun updateFields(id: Long, fields: List<String>)
}

class BridgeException(message: String) : Exception(message)

/** Same method set as ankideutsch.mobile.Bridge; GoCore adapts it (Task 6). */
class AnkiDroidBridge(private val store: AnkiStore) {
    fun deckNames(): String
    fun addNote(deck: String, front: String, back: String, tags: String): Long
    fun findNotes(deck: String): String
    fun updateField(noteId: Long, field: String, value: String)
    companion object { const val OWN_MODEL = "Basic (anki-deutsch)" }
}
```

Behavior the tests pin:
- `deckNames`: JSON array of names, sorted case-insensitively.
- `addNote`: deck resolved by exact name, else `BridgeException("deck \"X\" not found in AnkiDroid")`. Model: the first, in the order `Basic`, `OWN_MODEL`, of the existing models with that name whose field names contain both `Front` and `Back`; if none, `addBasicModel(OWN_MODEL)`. The chosen model id is cached in the bridge. When `Front` is the model's first field and `hasDuplicate(model, front)`, throw `BridgeException("\"<front>\" is already in AnkiDroid")` (spec: duplicates are refused by default). Tags via `splitTags`.
- `findNotes`: `store.findNotes(deckQuery(deck))`; field names looked up once per model id; notes whose model lacks `Front` or `Back` are skipped; result via `encodeNotes`.
- `updateField`: unknown note → `BridgeException("note <id> not found")`; unknown field → `BridgeException("note <id> has no field \"<field>\"")`; otherwise `updateFields(id, replaceField(…))`.

- [ ] **Step 1: Write the failing tests** against a `FakeStore` (mutable maps for decks/models/fieldNames/notes; records `addNote` and `updateFields` calls; counts `fieldNames` calls):
  - `deckNames returns sorted names`
  - `addNote uses Basic and places fields by name` (model `Basic` with fields `[Back, Front]` → stored fields `[back, front]`, tags `[german, auto]`, deck id of the named deck)
  - `addNote fails for an unknown deck`
  - `addNote skips a Basic model without Front and Back and creates its own` (localized Basic with `[Вопрос, Ответ]` → `addBasicModel("Basic (anki-deutsch)")` called once, note stored under the new id)
  - `addNote reuses its own model when it exists` (no `addBasicModel` call)
  - `addNote refuses a duplicate` (nothing stored)
  - `addNote resolves the model only once` (two adds → `models()` called once)
  - `findNotes searches the escaped deck query and maps fields by name`
  - `findNotes skips notes without Front and Back`
  - `findNotes reads field names once per model`
  - `updateField keeps the other fields` (fields `[w, "", extra]`, update `Back` → `[w, new, extra]`)
  - `updateField fails for a missing note`, `updateField fails for an unknown field`
- [ ] **Step 2:** Run `G :app:testDebugUnitTest --tests '*AnkiDroidBridgeTest'`. Expected: compilation fails, unresolved `AnkiDroidBridge`.
- [ ] **Step 3:** Implement `AnkiStore.kt` and `AnkiDroidBridge.kt`.
- [ ] **Step 4:** Run again. Expected: PASS, 13 tests.
- [ ] **Step 5:** Commit `Add the AnkiDroid bridge logic`.

### Task 4: AnkiStore on the real AnkiDroid API

**Files:**
- Create: `…/anki/ContentProviderStore.kt`

**Interfaces:**
- Consumes: `AnkiStore`, `NoteRow`, `splitFields`, `joinFields`, `splitTags`.
- Produces: `class ContentProviderStore(context: Context) : AnkiStore`; `companion object { const val PERMISSION = "com.ichi2.anki.permission.READ_WRITE_DATABASE"; fun isInstalled(context: Context): Boolean }` (`AddContentApi.getAnkiDroidPackageName(context) != null`).

Needs a ContentProvider, so it has no JVM test (TDD exception: thin adapter over a device API; exercised on a device in Task 8). Keep it free of logic — every decision lives in `AnkiDroidBridge`.

- [ ] **Step 1:** Implement with `com.ichi2.anki.api.AddContentApi` (`deckList`, `modelList`, `getFieldList`, `addNewBasicModel`, `findDuplicateNotes(mid, key)`, `addNote`, `updateNoteFields`) and `FlashCardsContract.Note` for the two queries: `findNotes` queries `Note.CONTENT_URI` with projection `[_ID, MID, FLDS, TAGS]` and the search string as `selection`; `note(id)` queries `Uri.withAppendedPath(Note.CONTENT_URI, id.toString())`. A `null` from an API call that must return a value (deck list, model list, new model id, new note id, query cursor) throws `IllegalStateException("AnkiDroid did not answer (<what>)")`; `updateNoteFields` returning `false` throws likewise. Close cursors with `use`.
- [ ] **Step 2:** Run `task android:apk`. Expected: `BUILD SUCCESSFUL`.
- [ ] **Step 3:** Commit `Add the AnkiDroid ContentProvider store`.

### Task 5: SQLite offline dictionary (Go)

Requested after the plan was first written: the offline dictionary on the phone must not be loaded into memory (~74 MB heap, slow start). The Go offline client gains an SQLite backend; JSONL keeps working, so the desktop defaults and the Arch package are unchanged.

**Files:**
- Create: `internal/lexicon/wiktextract/sqlite.go`
- Modify: `internal/lexicon/wiktextract/client.go`, `cmd/wikt-import/main.go`, `cmd/anki/main.go` (close the dictionary on exit if it holds one), `go.mod`/`go.sum` (`modernc.org/sqlite`, pure Go — no cgo on desktop/Windows)
- Test: `internal/lexicon/wiktextract/sqlite_test.go`, `cmd/wikt-import/main_test.go`
- Docs: `docs/implementation-plan.md` (wiktextract + §7), `docs/functional-spec.md` (Источник данных), `README.md` (Offline dictionary)

**Interfaces:**
- Produces:

```go
// sqlite.go
type SQLiteWriter struct{ /* db, tx, insert stmt */ }
func CreateSQLite(path string) (*SQLiteWriter, error)   // replaces an existing file
func (w *SQLiteWriter) Add(word *lexicon.Word) error    // first entry per lemma wins; empty lemma is skipped
func (w *SQLiteWriter) Close() error                    // commits; the file is complete only after Close

// client.go
func Open(path string) (*Client, error)   // sniffs the 16-byte header "SQLite format 3\x00": SQLite-backed, else JSONL in memory
func (c *Client) Close() error            // no-op for JSONL
func (c *Client) Len() int                // unchanged contract
func (c *Client) Lookup(ctx context.Context, lemma string) (*lexicon.Word, error) // unchanged contract
```

- Schema (`PRAGMA user_version = 1`): `words(id INTEGER PRIMARY KEY, lemma TEXT NOT NULL UNIQUE, folded TEXT NOT NULL, data TEXT NOT NULL)` + `INDEX words_folded ON words(folded, id)`. `data` is the JSON of `lexicon.Word` (same encoding as a JSONL line); `folded` is `strings.ToLower(lemma)` computed in Go (SQLite's `lower()` is ASCII-only and would miss Ä/Ö/Ü). The file is opened read-only and immutable (no journal files next to it). A file with another `user_version` fails `Open` with an error naming both versions.
- `wikt-import`: the output format follows the `-out` suffix (`.sqlite` / `.db` → SQLite, anything else → JSONL as today). New flag `-compact`: the input is already a compact JSONL dump (one `lexicon.Word` per line) rather than a raw kaikki dump — converts an existing `de-compact.jsonl` without the 3 GB download.

- [ ] **Step 1: Write the failing tests.** `sqlite_test.go` (dictionary built with `CreateSQLite` in `t.TempDir()`):
  - `TestSQLiteLookupExact` — added `Obst` (noun, neuter) comes back field-for-field equal
  - `TestSQLiteLookupFoldsCase` — `obst` finds `Obst`; `ÄRGER` finds `Ärger` (non-ASCII folding)
  - `TestSQLiteExactBeatsFolded` — with `Morgen` and `morgen` both stored, each lookup returns its own entry
  - `TestSQLiteFirstEntryWins` — two `Add` calls for one lemma keep the first; `Len() == 1`
  - `TestSQLiteNotFound` — `errors.Is(err, lexicon.ErrNotFound)`
  - `TestSQLiteLen`, `TestSQLiteSkipsEmptyLemma`
  - `TestOpenRejectsUnknownSchemaVersion` — `user_version = 99` → error containing `99`
  - `TestOpenStillReadsJSONL` — the existing JSONL fixture path keeps working through `Open`
  - `TestSQLiteLookupHonorsContext` — cancelled ctx → `context.Canceled`
  `main_test.go`: `TestRunWritesSQLiteBySuffix` (raw fixture from `internal/lexicon/wiktextract/testdata` → `.sqlite` → `wiktextract.Open` finds the lemma) and `TestRunCompactInput` (compact JSONL line in, `-compact`, SQLite out).
- [ ] **Step 2:** Run `go test ./internal/lexicon/wiktextract/ ./cmd/wikt-import/`. Expected: build fails (`undefined: CreateSQLite`, wrong `run` arity).
- [ ] **Step 3:** `go get modernc.org/sqlite`, implement. `run(inPath, outPath string, compact bool) error`.
- [ ] **Step 4:** Run `task test` and `task lint`. Expected: pass. Run `task mobile:check && task mobile:aar`. Expected: the `.aar` still builds for all four ABIs (proves the pure-Go driver cross-compiles for Android).
- [ ] **Step 5:** Update the docs listed above. Commit `Add an SQLite backend for the offline dictionary`.

### Task 6: Core facade and dictionary download

**Files:**
- Create: `…/core/Core.kt`, `…/core/GoCore.kt`, `…/dict/DictionaryDownloader.kt`
- Test: `…/dict/DictionaryDownloaderTest.kt`

**Interfaces:**
- Consumes: `AnkiDroidBridge` (Task 3); Go bindings `ankideutsch.mobile.{Mobile, App, Bridge, Note, Scan, Suggestion}`.
- Produces:

```kotlin
// core/Core.kt
data class Card(val front: String, val back: String, val tags: String)
data class ScanItem(val lemma: String, val preview: String, val skipped: Boolean, val reason: String)
data class ApplyOutcome(val updated: Int, val failed: Int)
interface ScanSession {
    val items: List<ScanItem>
    fun apply(selected: Set<Int>): ApplyOutcome   // indices into items
}
interface Core {
    val offline: Boolean
    fun decks(): List<String>
    fun preview(lemma: String): Card?             // null: not in the dictionary
    fun add(deck: String, card: Card): Long
    fun scan(deck: String): ScanSession
}

// core/GoCore.kt
class GoCore(bridge: AnkiDroidBridge, dictPath: String) : Core   // Mobile.newApp(adapter, dictPath)

// dict/DictionaryDownloader.kt
object DictionaryDownloader {
    const val URL = "https://github.com/uroborosq/anki-deutsch/releases/latest/download/de-compact.sqlite.gz"
    const val FILE_NAME = "de-compact.sqlite"
    /** Gunzips [source] into [target] via "<target>.part" + rename; on any failure the part file is deleted and [target] is untouched. */
    fun install(source: InputStream, target: File, onProgress: (bytesWritten: Long) -> Unit = {})
    fun open(url: String = URL): InputStream      // HttpURLConnection, follows redirects, non-200 -> IOException("HTTP <code>")
}
```

`GoCore.scan` copies each `Suggestion` into a `ScanItem`; `apply` sets `Selected = index in selected` on every Go suggestion, then calls `App.apply`. `GoCore` has no JVM test (it needs the native library); it is a field-for-field mapping checked on a device in Task 8.

- [ ] **Step 1: Write the failing tests** (`DictionaryDownloaderTest`, JUnit `TemporaryFolder`):
  - `install gunzips into the target` — gzip of `"{\"w\":\"Obst\"}\n"` → target content equals it, no `.part` file left
  - `install reports progress` — last reported value equals the unzipped length
  - `install replaces an existing target`
  - `install leaves no file when the body is not gzip` — plain bytes → throws `IOException`, neither target nor `.part` exists
  - `install keeps the old target when the stream breaks` — a stream that throws after the gzip header; existing target content unchanged, no `.part`
- [ ] **Step 2:** Run `G :app:testDebugUnitTest --tests '*DictionaryDownloaderTest'`. Expected: compilation fails, unresolved `DictionaryDownloader`.
- [ ] **Step 3:** Implement the three files.
- [ ] **Step 4:** Run again. Expected: PASS, 5 tests. Then `task android:apk`. Expected: `BUILD SUCCESSFUL` (proves `GoCore` compiles against the generated bindings).
- [ ] **Step 5:** Commit `Add the Core facade and the dictionary downloader`.

### Task 7: MainViewModel state machine

**Files:**
- Create: `…/ui/Screen.kt`, `…/ui/MainViewModel.kt`
- Test: `…/ui/MainViewModelTest.kt` (in-file `FakeCore`, `StandardTestDispatcher` injected)

**Interfaces:**
- Consumes: `Core`, `ScanSession`, `Card`, `ScanItem`, `ApplyOutcome`.
- Produces:

```kotlin
// ui/Screen.kt
data class Notice(val text: String, val isError: Boolean)
sealed interface DictStatus {
    data object Live : DictStatus; data object Offline : DictStatus
    data class Downloading(val bytes: Long) : DictStatus
    data class Failed(val message: String) : DictStatus
}
sealed interface Screen {
    data class Loading(val message: String) : Screen
    data class Fatal(val message: String) : Screen
    data class Decks(val decks: List<String>) : Screen
    data class Mode(val deck: String) : Screen
    data class Input(val deck: String, val word: String = "", val notice: Notice? = null, val busy: Boolean = false) : Screen
    data class Preview(val deck: String, val word: String, val card: Card, val busy: Boolean = false) : Screen
    data class Editor(val deck: String, val word: String, val card: Card, val manual: Boolean) : Screen
    data class ScanList(val deck: String, val items: List<ScanItem>, val selected: Set<Int>, val busy: Boolean = false) : Screen
    data class ScanDone(val deck: String, val updated: Int, val failed: Int, val skipped: Int) : Screen
}

// ui/MainViewModel.kt
class MainViewModel(private val io: CoroutineDispatcher = Dispatchers.IO) : ViewModel() {
    val screen: StateFlow<Screen>           // starts as Loading("Starting…")
    val dict: StateFlow<DictStatus>         // starts as Live
    /** Idempotent until it fails: builds the Core off the main thread, then loads decks. */
    fun start(coreFactory: () -> Core, installDictionary: (onProgress: (Long) -> Unit) -> Unit)
    fun retry()                             // from Fatal: rebuild the Core and reload decks
    fun selectDeck(deck: String); fun chooseAdd(); fun chooseScan()
    fun setWord(word: String); fun lookup(); fun manual(); fun clear()
    fun add(); fun edit(); fun save(front: String, back: String)
    fun toggle(index: Int); fun apply()
    fun downloadDictionary()
    /** Cancel / system back. Returns false when the app should close (Decks, Fatal, Loading). */
    fun back(): Boolean
}
```

Transitions the tests pin (spec: functional-spec "Поведение интерфейса", "Обработка ошибок"):
- `start` → `Decks(sorted as returned)`; factory or `decks()` throwing → `Fatal(message)`; `retry` after a fix → `Decks`. `dict` becomes `Offline` when `core.offline`.
- `selectDeck` → `Mode`; `chooseAdd` → `Input(deck)`.
- `lookup`: blank word (after trim) is a no-op; otherwise `Input(busy = true)`, then found → `Preview(word, card)`; `null` → `Input(word kept, Notice("“<word>” was not found in the dictionary", isError = true))`; exception → `Input(word kept, Notice(<message>, true))`. The lemma passed to `preview` is the trimmed word.
- `Preview`: `add` → `busy`, then `Input(word = "", Notice("Added note <id>", false))`; failure → `Input(word kept, Notice(<message>, true))`. `edit` → `Editor(manual = false)`. `back` → `Input(word kept, notice = null)`.
- `manual` (non-blank word) → `Editor(card = Card(front = word, back = "", tags = "german manual"), manual = true)`.
- `Editor`: `save(front, back)` → `Preview` with the card's front/back replaced and tags kept; `save` with a blank front is a no-op; `back` → `Input(word kept)` when `manual`, else `Preview` with the unedited card.
- `clear` → `Input(word = "", notice = null)`. `setWord` clears the notice.
- `chooseScan` → `Loading("Scanning “<deck>”…")`, then `ScanList(selected = indices of non-skipped items)`; an empty scan → `ScanDone(0, 0, 0)`; exception → `Fatal(message)` (scan failures are AnkiDroid/permission failures; `retry` reloads decks).
- `toggle(i)` flips membership; toggling a skipped item or an out-of-range index is a no-op.
- `apply`: empty selection is a no-op; otherwise `busy`, then `ScanDone(updated, failed, skipped = number of skipped items)`; exception → `Fatal(message)`.
- `back`: `Mode` → `Decks` (decks kept from `start`, no reload); `Input`/`ScanList`/`ScanDone` → `Mode`; returns `true` and does nothing while `busy`.
- `downloadDictionary`: `dict` → `Downloading(bytes)` via `onProgress`, then the Core is rebuilt with the factory and `dict` → `Offline` (or `Live` if the rebuilt Core is not offline); failure → `Failed(message)`, old Core kept. A second call while `Downloading` is a no-op. The current `screen` is untouched.

- [ ] **Step 1: Write the failing tests**, one per bullet above (≈30 tests; names like `lookup of an unknown word keeps the word and shows an error`, `core failure while loading decks shows Fatal`, `skipped suggestions cannot be selected`, `apply reports updated failed and skipped`, `back while busy is ignored`, `download failure keeps the live dictionary`). Use `Dispatchers.setMain(testDispatcher)` and `advanceUntilIdle()`; assert on `screen.value` / `dict.value` and on what `FakeCore` recorded (`previewed`, `added: List<Pair<String, Card>>`, `applied: Set<Int>`).
- [ ] **Step 2:** Run `G :app:testDebugUnitTest --tests '*MainViewModelTest'`. Expected: compilation fails, unresolved `MainViewModel`.
- [ ] **Step 3:** Implement `Screen.kt` and `MainViewModel.kt`. State lives in `MutableStateFlow`s; every Core call is `viewModelScope.launch { withContext(io) { … } }`; exceptions map to `e.message ?: e.toString()`.
- [ ] **Step 4:** Run again. Expected: PASS. Then `task android:test`. Expected: `BUILD SUCCESSFUL`, all suites green.
- [ ] **Step 5:** Commit `Add the main view model state machine`.

### Task 8: Compose UI, access gating, docs

**Files:**
- Create: `…/ui/Screens.kt`
- Modify: `…/MainActivity.kt`, `android/app/src/main/res/values/strings.xml`
- Modify (docs): `docs/implementation-plan.md` §7 and "Порядок реализации" item 9, `docs/functional-spec.md` "Android-версия", `README.md` "Android" + layout, `CLAUDE.md` layout block and Commands

**Interfaces:**
- Consumes: `MainViewModel`, `Screen`, `DictStatus`, `ContentProviderStore.{PERMISSION, isInstalled}`, `AnkiDroidBridge`, `GoCore`, `DictionaryDownloader`.
- Produces: `@Composable fun AppScreen(screen: Screen, dict: DictStatus, actions: MainViewModel)` in `ui/Screens.kt`.

UI code is verified by build + device, not unit tests (TDD exception: declarative rendering of already-tested state).

- [ ] **Step 1:** `MainActivity`: `enableEdgeToEdge()`; a composable gate re-evaluated on `ON_RESUME`:
  - AnkiDroid not installed → message "AnkiDroid is not installed. Anki Deutsch stores its cards in AnkiDroid." with buttons `Install AnkiDroid` (`market://details?id=com.ichi2.anki`, falling back to `https://f-droid.org/packages/com.ichi2.anki/`) and `Retry`.
  - Permission `PERMISSION` not granted → message "Anki Deutsch needs access to your AnkiDroid collection." with `Grant access` (`ActivityResultContracts.RequestPermission`); after a denial also show "If no dialog appears, open AnkiDroid once and try again, or grant the permission in system settings." with `Open settings` (`ACTION_APPLICATION_DETAILS_SETTINGS`).
  - Granted → `viewModel.start({ GoCore(AnkiDroidBridge(ContentProviderStore(applicationContext)), File(filesDir, DictionaryDownloader.FILE_NAME).path) }, { onProgress -> DictionaryDownloader.open().use { DictionaryDownloader.install(it, target, onProgress) } })` and `AppScreen`.
  - `BackHandler { if (!viewModel.back()) finish() }`.
- [ ] **Step 2:** `Screens.kt`, one private composable per `Screen`, Material 3, bottom-aligned action row, `imePadding()`:
  - `Loading` — centered progress + message. `Fatal` — message + `Retry`.
  - `Decks` — title "Choose a deck", `LazyColumn` of full-width rows.
  - `Mode` — deck name; rows `Add a word`, `Scan the deck`; dictionary line: `Live` → "Dictionary: live Wiktionary" + button `Download offline dictionary`; `Downloading` → "Downloading dictionary… <n> MB"; `Offline` → "Dictionary: offline"; `Failed` → error text + `Retry download`; `Back`.
  - `Input` — single-line field (IME action Search → `lookup`), notice (error color when `isError`), `Lookup`, `Manual`, `Clear`, `Back`; progress while `busy`.
  - `Preview` — card: front as title, back as text (lines kept); `Add`, `Edit`, `Cancel`.
  - `Editor` — `Front` single-line, `Back` multi-line (focused when `manual`), local `rememberSaveable` text state; `Save`, `Cancel`.
  - `ScanList` — rows with a checkbox, lemma and preview; skipped rows disabled, showing `reason`; whole row toggles; `Apply (N)` (disabled at 0), `Back`.
  - `ScanDone` — "Updated: N", "Failed: N", "Skipped: N" (or "Nothing to fill in" when all are 0); `Menu`.
- [ ] **Step 3:** Run `task android:test` and `task android:apk`. Expected: both `BUILD SUCCESSFUL`.
- [ ] **Step 4:** Device check, if a device or emulator with AnkiDroid is attached (`adb devices` lists one): `adb install -r android/app/build/outputs/apk/debug/app-debug.apk`, then walk both scenarios and read `adb logcat` for crashes. If none is attached, ledger `Task 8: device check not run — no device` and say so in the final message; do not claim the app works on a device.
- [ ] **Step 5:** Update the docs: mark the Kotlin app as implemented, describe the package layout above, the `AnkiStore`/`Core` seams, the model-resolution rule (`Basic` → `Basic (anki-deutsch)`), the dictionary being downloaded on request from the Mode screen (and that the release asset `de-compact.sqlite.gz` must be published for it to work), the `android:*` tasks and the toolchain (Arch packages, JDK 21, system Gradle). Add `android/` to the layout blocks.
- [ ] **Step 6:** Run `task test` and `task lint`. Expected: pass (Go untouched). Commit `Add the Compose UI and document the Android app`.

---

## Decisions that deviate from the spec text

- **Dictionary download is user-initiated** (a button on the Mode screen), not automatic on first launch: ~50 MB over a possibly metered connection should not start silently. The functional spec is updated in Task 8.
- **The Result screen is folded into Input** as a notice ("Added note 123"): on a phone a separate screen with only a `Next word` button is a wasted tap.
- **`findModelIdByName`** named in §7 does not exist in `AddContentApi`; the bridge matches by name over `getModelList()`.
- **No Gradle wrapper:** the build uses the system `gradle` package (project preference for distro packages). A wrapper can be added later with `gradle wrapper`.
