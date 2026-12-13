# Two-Way Cards Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One added word yields two cards (German → Russian and Russian → German) on both the desktop TUI and Android, through an app-owned note type `anki-deutsch`.

**Architecture:** `flashcard.Note` gains a `Translation` field and the `flashcard` root gains the single definition of the note type. Both card stores (`flashcard/anki` over AnkiConnect, `flashcard/ankidroid` over the Kotlin bridge) make sure the type exists before the first add and write three fields. The use-case layer fills `Translation`; both editors get a third field.

**Tech Stack:** Go 1.25, Bubble Tea, AnkiConnect, gomobile, Kotlin/Compose, AnkiDroid `AddContentApi` api-v1.1.0.

**Spec:** `docs/superpowers/specs/2026-12-13-two-way-cards-design.md`

## Global Constraints

- Note type name `anki-deutsch`; fields in order `Front`, `Back`, `Translation`.
- Card names `Deutsch → Russisch` and `Russisch → Deutsch`.
- The app never modifies an existing note type. A type named `anki-deutsch` is used when it has all three fields; templates and CSS are not compared.
- The note type is defined once, in Go (`internal/flashcard`); Kotlin receives it as JSON.
- `mobile/` exported API stays inside gomobile's type subset; run `task mobile:check` after changing it.
- Kotlin logic stays out of `ContentProviderStore`, `GoCore` and composables.
- `docs/functional-spec.md`, `docs/implementation-plan.md`, `CLAUDE.md` are updated in the task that changes the behavior they describe.
- Commit messages: subject + `Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>` via repeated `-m` flags. Work on branch `two-way-cards`.

## Review Focus

1. A type named `anki-deutsch` that lacks a field: the add fails with `note type "anki-deutsch" lacks field "<name>"` and nothing is created or altered. (Tasks 3, 5)
2. A word with no Russian translation: the note is added with an empty `Translation`, no error. (Tasks 2, 3)
3. The card store is unreachable during the type check: the error surfaces and the next add checks again instead of caching the failure. (Tasks 3, 5)
4. Scanning an old-type note (no `Translation` field): the update succeeds and writes only `Back`. (Tasks 3, 5)
5. A manual card with a multi-line Back and an empty `Translation`: `Translation` becomes the whole Back; a typed `Translation` is kept. (Tasks 6, 7)

---

### Task 1: Note model and note type definition

**Files:**
- Modify: `internal/flashcard/note.go`
- Create: `internal/flashcard/notetype.go`, `internal/flashcard/notetype_test.go`

**Interfaces — Produces:**

```go
const (FieldFront = "Front"; FieldBack = "Back"; FieldTranslation = "Translation")

type Note struct { ID uint64; Front, Back, Translation string; Tags []string }

type CardTemplate struct{ Name, Question, Answer string }
type NoteType struct {
    Name      string
    Fields    []string
    Templates []CardTemplate
    CSS       string
}
func DefaultNoteType() NoteType
// MissingField returns the first of t.Fields absent from have, or "".
func (t NoteType) MissingField(have []string) string
```

Exact values of `DefaultNoteType()`:

- Name `anki-deutsch`; Fields `Front`, `Back`, `Translation`.
- Template 1 `Deutsch → Russisch`: question `{{Front}}`, answer `{{FrontSide}}<hr id=answer>{{Back}}`.
- Template 2 `Russisch → Deutsch`: question `{{#Translation}}{{Translation}}{{/Translation}}`, answer `{{FrontSide}}<hr id=answer>{{Front}}<br><br>{{Back}}`.
- CSS `.card { font-family: arial; font-size: 20px; text-align: center; color: black; background-color: white; white-space: pre-wrap; }`

- [ ] **Step 1:** Tests in `notetype_test.go`: `TestDefaultNoteType` asserts the name, the field order, two templates with the names above, that template 2's question starts with `{{#Translation}}` and ends with `{{/Translation}}`, and that CSS contains `white-space: pre-wrap`. `TestMissingField`: `(["Front","Back"])` → `"Translation"`; `(["Back","Translation","Front","Extra"])` → `""`.
- [ ] **Step 2:** `go test ./internal/flashcard/` fails to compile.
- [ ] **Step 3:** Implement. `IsComplete` is unchanged.
- [ ] **Step 4:** `go test ./internal/flashcard/` passes; `go build ./...` passes.
- [ ] **Step 5:** Commit `Add the Translation field and the anki-deutsch note type`.

### Task 2: Use case fills Translation

**Files:**
- Modify: `internal/deckbuilder/usecase/translate.go`, `candidates.go`, `service.go`, `ports.go`; `internal/deckbuilder/suggestion.go` (comment only)
- Test: `internal/deckbuilder/usecase/usecase_test.go`, `candidates_test.go`; fakes under `usecasetest/` if they need the new field

**Interfaces — Consumes:** Task 1. **Produces:** `Variant.Note.Translation`; `Choice.Fields` may hold `"Translation"`; `Cards.Update` contract: fields the note's type lacks are skipped without error; `Cards.FindIncomplete` returns `Note.Translation` (empty for types without the field).

Rules:

- `translate`: `Translation = strings.Join(w.Russian, ", ")` (the same string as Back's first line).
- `variants`: when a group merges several backs, `Translation` is the group's distinct non-empty translations joined with `"; "`, in first-seen order.
- `ScanDeck`: `Fields` always has `Back`; it has `Translation` only when the variant's translation is non-empty **and** the scanned note's own `Translation` is blank (`strings.TrimSpace`).

- [ ] **Step 1:** Tests:
  - `TestTranslateTranslation`: noun with `Russian: {"фрукты", "плоды"}` → `"фрукты, плоды"`; word with no Russian → `""`.
  - `TestVariantsMergedTranslation`: two words with the same front, translations `"банк"` and `"скамья"` → one variant, `Translation == "банк; скамья"`; same translation twice → not repeated.
  - `TestScanDeckTranslationField`: note with blank Translation → `Fields == {"Back": …, "Translation": "…"}`; note with `Translation: "моё"` → `Fields` has only `Back`; word with no Russian → only `Back`.
- [ ] **Step 2:** `go test ./internal/deckbuilder/...` fails.
- [ ] **Step 3:** Implement; update the `Cards` port comment and the `Suggestion.Fields` comment.
- [ ] **Step 4:** `go test ./internal/deckbuilder/...` passes (fix golden expectations that now carry `Translation`).
- [ ] **Step 5:** Commit `Fill the Translation field from the dictionary`.

### Task 3: Desktop card store creates and uses the note type

**Files:**
- Modify: `pkg/ankiconnect/client.go`, `internal/flashcard/anki/adapter.go`, `cmd/anki/main.go`
- Test: `internal/flashcard/anki/adapter_test.go` (plus a client test file if the package has none and the adapter tests do not cover the envelopes)

**Interfaces — Consumes:** Task 1. **Produces:**

```go
// pkg/ankiconnect
type CardTemplate struct { Name string `json:"Name"`; Front string `json:"Front"`; Back string `json:"Back"` }
type CreateModelParams struct {
    ModelName     string         `json:"modelName"`
    InOrderFields []string       `json:"inOrderFields"`
    CSS           string         `json:"css"`
    IsCloze       bool           `json:"isCloze"`
    CardTemplates []CardTemplate `json:"cardTemplates"`
}
func (c *Client) ModelNames(ctx context.Context) ([]string, error)                  // action modelNames
func (c *Client) ModelFieldNames(ctx context.Context, model string) ([]string, error) // action modelFieldNames {"modelName"}
func (c *Client) CreateModel(ctx context.Context, p CreateModelParams) error          // action createModel

// internal/flashcard/anki
func NewAdapter(client *ankiconnect.Client) *Adapter
```

Behavior:

- Before the first `Add`, the adapter ensures `flashcard.DefaultNoteType()`: name absent from `modelNames` → `createModel`; present → `modelFieldNames`, and a missing field is the error `note type "anki-deutsch" lacks field "<name>"`. Success is cached for the adapter's lifetime (mutex-guarded); a failure is not cached.
- `Add` sends `Front`, `Back`, `Translation` with `ModelName: "anki-deutsch"`.
- `FindIncomplete` also reads `info.Fields["Translation"].Value` (absent → `""`).
- `Update`: first confirm in the AnkiConnect source (`updateNoteFields` in the raw mirror named in `CLAUDE.md`, or the add-on source) whether unknown field names are ignored. If they are, leave `Update` as is and say so in its comment. If they raise, filter `fields` to the names returned by `NotesInfo` for that note before sending.
- `cmd/anki/main.go`: remove the `-model` flag and `defaultModel`; fix the defaults comment.

- [ ] **Step 1:** Tests against an `httptest.Server` that records actions:
  - `TestAddCreatesNoteTypeOnce`: `modelNames` returns `[]`; two `Add` calls → exactly one `createModel` whose params equal the default type (fields, two templates, CSS, `isCloze:false`), two `addNote`.
  - `TestAddUsesExistingNoteType`: `modelNames` has `anki-deutsch`, `modelFieldNames` returns the three fields plus `Extra` → no `createModel`.
  - `TestAddRejectsNoteTypeWithoutField`: `modelFieldNames` returns `["Front","Back"]` → error containing `note type "anki-deutsch" lacks field "Translation"`, no `addNote`, no `createModel`.
  - `TestAddRetriesNoteTypeCheckAfterFailure`: first `modelNames` answers with an AnkiConnect error → `Add` fails; second `Add` succeeds.
  - `TestAddSendsThreeFields`: `addNote` fields are `{"Front":"der Hund","Back":"собака","Translation":"собака"}`; with an empty translation the key is present with `""`.
  - `TestFindIncompleteReadsTranslation`: one note with a Translation field, one of a type without it → `"моё"` and `""`.
  - A test for `Update` matching whichever branch the source check selected.
- [ ] **Step 2:** `go test ./internal/flashcard/anki/ ./pkg/...` fails.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `task test` and `task lint` pass.
- [ ] **Step 5:** Update `docs/functional-spec.md` («Формат карточки»: type, three fields, two cards, the empty-Translation rule; scan section: two fields, filled Translation kept; a new «Синхронизация» paragraph) and `docs/implementation-plan.md` (flag list without `-model`; adapter actions `modelNames`/`modelFieldNames`/`createModel`).
- [ ] **Step 6:** Commit `Create two-way notes of the anki-deutsch type on the desktop`.

### Task 4: Go side of the Android bridge

**Files:**
- Modify: `internal/flashcard/ankidroid/adapter.go`, `mobile/mobile.go`
- Test: `internal/flashcard/ankidroid/adapter_test.go`, `mobile/mobile_test.go`

**Interfaces — Consumes:** Task 1. **Produces:**

```go
// ankidroid.Store and mobile.Bridge (identical method sets)
AddNote(deck, noteType, front, back, translation, tags string) (int64, error)
FindNotes(deck string) (string, error) // elements gain "translation": string
// mobile
type Note struct { ID int64; Front, Back, Translation, Tags string }
```

`noteType` is the JSON of `flashcard.DefaultNoteType()`, encoded once in `NewAdapter`:

```json
{"name":"anki-deutsch","fields":["Front","Back","Translation"],
 "templates":[{"name":"…","question":"…","answer":"…"},{…}],"css":"…"}
```

- [ ] **Step 1:** Tests: `TestAddPassesNoteTypeAndTranslation` (the fake store receives JSON that unmarshals to the default type, and the translation); `TestFindIncompleteReadsTranslation` (`"translation":"моё"` → `Note.Translation`; key absent → `""`); in `mobile_test.go`, a round trip `fromNote`/`toNote` keeps `Translation`.
- [ ] **Step 2:** `go test ./internal/flashcard/ankidroid/ ./mobile/` fails.
- [ ] **Step 3:** Implement; update the `Store` and `Bridge` comments (the Kotlin side no longer owns the type definition, only field positions).
- [ ] **Step 4:** `task test`, `task lint`, `task mobile:check` pass.
- [ ] **Step 5:** Commit `Pass the note type and the translation over the Android bridge`.

### Task 5: Kotlin bridge creates and uses the note type

**Files:**
- Modify: `android/app/src/main/kotlin/io/github/uroborosq/ankideutsch/anki/{AnkiStore,AnkiDroidBridge,ContentProviderStore,Fields}.kt`, `core/GoCore.kt` (the `GoBridge` class only)
- Test: `android/app/src/test/kotlin/io/github/uroborosq/ankideutsch/anki/{AnkiDroidBridgeTest,FieldsTest}.kt`

**Interfaces — Consumes:** Task 4's bridge signature and JSON. **Produces:**

```kotlin
const val TRANSLATION = "Translation"
data class TemplateSpec(val name: String, val question: String, val answer: String)
data class NoteTypeSpec(val name: String, val fields: List<String>, val templates: List<TemplateSpec>, val css: String)
fun decodeNoteType(json: String): NoteTypeSpec
fun placeFields(fieldNames: List<String>, values: Map<String, String>): List<String>? // null when a key is not a field
data class NoteJson(val id: Long, val front: String, val back: String, val translation: String, val tags: List<String>)

interface AnkiStore { fun addModel(spec: NoteTypeSpec): Long /* replaces addBasicModel */ }

class AnkiDroidBridge {
    fun addNote(deck: String, noteType: String, front: String, back: String, translation: String, tags: String): Long
}
```

Behavior:

- Type choice: among `store.models()` entries named exactly `spec.name`, in ascending id order, the first whose field names contain all of `spec.fields`. None with that name → `store.addModel(spec)`. Some with that name but none complete → `BridgeException("note type \"anki-deutsch\" lacks field \"<first missing field of the lowest-id one>\"")`. The chosen id is cached; a failure is not.
- `OWN_MODEL` and `PREFERRED_MODELS` are removed.
- `findNotes`: still only notes whose type has `Front` and `Back`; `translation` is the `Translation` field's value, `""` when the type has none.
- `updateField`: a field the note's type lacks → return without writing. A missing note still throws.
- `ContentProviderStore.addModel`: `api.addNewCustomModel(name, fields, cardNames, qfmt, afmt, css, null, null)`, null → `noAnswer("new note type")`. Check the parameter list against the `AddContentApi` class of the pinned library before writing it.

- [ ] **Step 1:** Tests (extend `FakeStore`: `addModel` records the spec and registers its fields; allow two models with one name):
  - `addNote creates the note type from the spec`, `addNote reuses a note type with the fields` (extra field tolerated, values land at the right positions), `addNote picks the lowest id among same-named types with the fields`, `addNote refuses a note type lacking a field` (message above; nothing added, nothing created), `addNote resolves the note type only once`, `addNote checks the note type again after a failure`.
  - `findNotes carries the translation` (new type → value; Basic type → `""`).
  - `updateField skips a field the note type lacks` (no `updateFields` call, no exception).
  - `FieldsTest`: `decodeNoteType` of the Task 4 JSON; `placeFields` with three values, and null for an unknown key.
- [ ] **Step 2:** `task android:test` fails.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `task android:test` passes.
- [ ] **Step 5:** Update `docs/functional-spec.md` (Android section: note type bullets) and `docs/implementation-plan.md` (bridge section: `AddNote`, `FindNotes`, `UpdateField`, `addNewCustomModel`).
- [ ] **Step 6:** Commit `Create two-way notes of the anki-deutsch type in AnkiDroid`.

### Task 6: TUI editor and preview

**Files:**
- Modify: `internal/tui/model.go`, `actions.go`, `keys.go`, `buttons.go`, `mouse.go` (zone for the new field), wherever the preview is rendered
- Test: `internal/tui/model_test.go`, `actions_test.go`

**Interfaces — Consumes:** `flashcard.Note.Translation`.

Behavior:

- The editor has a third single-line field `Translation` below Back (`textinput`, `CharLimit` 256). Focus order Front → Back → Translation; the existing keys that move between Front and Back extend to the third field following the pattern already used for the first two.
- Opening the editor on a dictionary card fills it from `note.Translation`; the manual editor opens it empty.
- Saving: `note.Translation = strings.TrimSpace(value)`; when `manualEdit` and that is empty, `note.Translation = note.Back`.
- The preview shows, after the Back, the line `Reverse: <Translation>`, or `Reverse: —` when it is empty.

- [ ] **Step 1:** Tests: `TestEditorKeepsTranslation` (dictionary card, edit Translation, save → value kept; cleared → stays empty); `TestManualEditorCopiesBack` (Back `"собака\nпёс"`, empty Translation → `"собака\nпёс"`; typed `"пёс"` → `"пёс"`); `TestPreviewShowsReverse` (both forms of the line).
- [ ] **Step 2:** `go test ./internal/tui/` fails.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `task test`, `task lint` pass.
- [ ] **Step 5:** Update `docs/functional-spec.md` (TUI editor, manual card, preview) and `docs/implementation-plan.md` (TUI state: editor fields).
- [ ] **Step 6:** Commit `Edit and preview the reverse question in the TUI`.

### Task 7: Android editor and preview

**Files:**
- Modify: `android/app/src/main/kotlin/io/github/uroborosq/ankideutsch/core/{Core,GoCore}.kt`, `ui/{MainViewModel,Screens}.kt` (`Screen.kt` only if the editor state needs it)
- Test: `android/app/src/test/kotlin/io/github/uroborosq/ankideutsch/ui/MainViewModelTest.kt`

**Interfaces — Consumes:** `mobile.Note.Translation` (Task 4). **Produces:** `data class Card(val front: String, val back: String, val translation: String, val tags: String)`; `MainViewModel.save(front: String, back: String, translation: String)`.

Behavior: the same rules as Task 6. `manual()` opens `Card(front, back = "", translation = "", tags = MANUAL_TAGS)`. `save` trims `translation`; for a manual editor an empty one becomes `back`. The editor screen has a third text field labelled `Translation`; the preview screen shows `Reverse: …` / `Reverse: —`. `GoCore` maps `translation` both ways.

- [ ] **Step 1:** Tests: `save keeps the translation of a dictionary card`, `save leaves a cleared translation empty`, `manual card without a translation copies the back`, `manual card keeps a typed translation`, and the existing add test asserts the `Card` passed to `Core` carries the translation.
- [ ] **Step 2:** `task android:test` fails.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `task android:test` passes; `task android:apk` builds.
- [ ] **Step 5:** Update `docs/functional-spec.md` (Android editor/preview bullets).
- [ ] **Step 6:** Commit `Edit and preview the reverse question on Android`.

### Task 8: Device check, README, final verification

**Files:** `README.md`, `docs/functional-spec.md`, `CLAUDE.md`

- [ ] **Step 1:** `task check` (or `task test` + `task lint`), `task mobile:check`, `task android:test` all pass.
- [ ] **Step 2:** If Anki with AnkiConnect answers on `http://localhost:8765`: add a word through the built binary into a scratch deck, confirm via `findCards` that the note has two cards, add a word without a Russian translation and confirm one card, then delete the scratch notes and deck. If it does not answer, record that this was not run.
- [ ] **Step 3:** If `adb devices` lists a device with AnkiDroid: install the debug APK, add a word, and scan a deck holding an `anki-deutsch` note with an empty Back; record whether AnkiDroid generated the reverse card after `updateNoteFields`. If it did not, or no device is attached, write the limitation into the Android section of `docs/functional-spec.md` (as confirmed, or as not yet verified).
- [ ] **Step 4:** `README.md`: two cards per word; the type is created automatically; sync the collection after the first add on one device before the first add on the other; old notes stay one-way and are not seen by the duplicate check. `CLAUDE.md`: adjust the `flashcard` layout lines if they no longer describe the package.
- [ ] **Step 5:** Commit `Document two-way cards`.
