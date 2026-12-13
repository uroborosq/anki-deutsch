# Homographs and Typing Suggestions Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A lookup returns every dictionary entry with the typed spelling (several cards for `See`, `schmuck`, `essen`), and the word input shows suggestions (prefix completions plus near-misses by Levenshtein distance) with a short translation — in the desktop TUI and the Android app.

**Architecture:** The offline dictionary becomes SQLite-only (schema 2, one row per dump entry). The `Dictionary` port returns a slice; completion is an optional second port. Ranking, narrowing by article/`sich`/case and merging of same-Front candidates live in `deckbuilder/usecase`; the TUI, `mobile/` and the Kotlin app only render variants and choices.

**Tech Stack:** Go 1.25, `modernc.org/sqlite`, Bubble Tea, gomobile (`mobile/`), Kotlin/Compose (`android/`), JUnit 4.

**Spec:** `docs/superpowers/specs/2026-12-13-homographs-suggestions-design.md` (Russian). Read it before your task; this plan pins names and signatures, the spec pins behavior.

## Global Constraints

- Build on the **current working tree**, not HEAD: it holds the user's uncommitted edits (`Taskfile.yml`, `cmd/wikt-import`, `README.md`, `CLAUDE.md`, `docs/implementation-plan.md`). Do not revert them.
- **Do not commit, branch, stash or push.** The user commits at the end.
- Touch only the files listed in your task. Tasks 2–5 run in parallel in one tree; a file outside your list belongs to someone else. If you need a change there, report it instead of making it.
- No lemmatization: inflected "form-of" pages stay dropped at import.
- The online adapter `internal/lexicon/wiktionary` returns exactly one candidate and has no completions.
- Scanning never creates notes and writes only `Back`.
- Matching is case-insensitive via `strings.ToLower`; lengths and edit distance are counted in runes, never bytes.
- Completion constants: at most `6` rows; start at `2` typed runes; near-miss threshold `1` edit for a typed word shorter than `6` runes, `2` edits from `6` runes.
- Layering (CLAUDE.md): subdomain roots hold only the model; ports are declared in `deckbuilder/usecase`; the TUI and `mobile/` talk only to `usecase.Service`; `mobile/` exported API stays within gomobile's type subset (no slices, maps, `context`, unsigned ints, more than two results).
- UI copy is English, button labels in the existing style (`Add (N)`, `Edit`, `Cancel`, `Variant`).
- Verification commands: `go build ./...`, `go test ./...`, `go vet ./...`, `task mobile:check`, `task android:test` (Gradle needs `JAVA_HOME=/usr/lib/jvm/java-21-openjdk`; the task sets it). `golangci-lint` is not installed here; run `gofmt -l .` instead and expect no output.

## Review Focus

1. Stale completion results: a reply for `manc` arriving after the text became `manch`, or after a lookup started, must be dropped and must not reopen the block (Task 4 `TestStaleCompletionDropped`; Task 6 `stale completions are ignored`).
2. Non-ASCII input: `über`, `Straße`, `äpfel` — prefix bound and distance work on runes; `ÄPFEL` finds `Äpfel` (Task 2 `TestCompleteUmlauts`).
3. Completion text that is empty after lemma extraction, one rune long, or holds `%`, `_`, `'`, `*` — no error, no match-everything (Task 2 `TestCompleteOddInput`; Task 3 `TestCompleteShortText`).
4. A schema-1 or JSONL file at the dictionary path, and `Close` while the spelling list is still loading — a clear error, no crash, no data race (Task 2 `TestOpenRejectsOldFormats`, `TestCloseDuringLoad` under `-race`).
5. Adding several variants where one fails (Anki rejects a duplicate Front): the others stay added and the result names each outcome; `Add` does nothing with zero rows checked (Task 4 `TestVariantsPartialFailure`, `TestVariantsAddDisabledWhenNoneChecked`; Task 6 same names).

---

## File Structure

| File | Responsibility |
| --- | --- |
| `internal/lexicon/word.go` | + `Word.ProperName`, + `Match` |
| `internal/deckbuilder/suggestion.go` | scan `Suggestion` with `Choices` |
| `internal/deckbuilder/variant.go` (new) | `Variant`, `Completion` |
| `internal/deckbuilder/usecase/ports.go` | `Dictionary`, `Completer`, `Service` |
| `internal/deckbuilder/usecase/candidates.go` (new) | front parsing, narrowing, ranking, merging |
| `internal/deckbuilder/usecase/service.go`, `translate.go` | use cases built on the above |
| `internal/lexicon/wiktextract/sqlite.go`, `client.go`, `parse.go` | schema 2, lookup of all rows, name flag |
| `internal/lexicon/wiktextract/complete.go` (new) | prefix query, spelling list, bounded Levenshtein |
| `cmd/wikt-import/main.go` | no per-lemma dedup |
| `internal/tui/completions.go`, `variants.go` (new) | completion block; variants screen |
| `internal/tui/*.go` | wiring of the two, scan variant switch |
| `mobile/mobile.go` | bindable `Variants`, `Completions`, scan choices |
| `android/.../core`, `ui`, `dict` | Kotlin mirror |
| `cmd/anki/main.go`, `Taskfile.yml`, `packaging/arch/PKGBUILD`, docs | SQLite as the only desktop format |

Execution order: **Task 1** alone → **Tasks 2, 3, 4, 5** in parallel → **Task 6** → **Task 7**.

---

### Task 1: Contracts (model, ports, fakes) — repository compiles

**Files:**
- Modify: `internal/lexicon/word.go`, `internal/deckbuilder/suggestion.go`, `internal/deckbuilder/usecase/ports.go`, `internal/deckbuilder/usecase/service.go`, `internal/deckbuilder/usecase/usecasetest/fakes.go`, `internal/deckbuilder/usecase/usecase_test.go`
- Create: `internal/deckbuilder/variant.go`, `internal/deckbuilder/suggestion_test.go`
- Modify (minimal, to keep the build green): `internal/lexicon/wiktextract/client.go`, `internal/lexicon/wiktextract/sqlite.go`, `internal/lexicon/wiktionary/client.go`, `internal/tui/commands.go`, `mobile/mobile.go` and the tests of these packages

**Interfaces — Produces:**

```go
// internal/lexicon/word.go
type Word struct { /* existing fields */ ; ProperName bool } // kaikki pos "name": surname, toponym

// Match is one spelling suggested for a partly typed word, with every entry spelled that way (dump order).
type Match struct {
	Lemma string
	Words []Word
}

// internal/deckbuilder/variant.go
type Variant struct {
	Note        flashcard.Note
	Preselected bool
	ProperName  bool // every merged entry is a proper name
}
type Completion struct{ Lemma, Gloss string }

// internal/deckbuilder/suggestion.go
type Choice struct {
	Front   string            // the variant's card front, for display ("der See")
	Fields  map[string]string
	Preview string
}
type Suggestion struct {
	NoteID  uint64
	Lemma   string
	Front   string            // mirrors Choices[Chosen]
	Fields  map[string]string // mirrors Choices[Chosen]
	Preview string            // mirrors Choices[Chosen]
	Skipped bool
	Reason  string
	Choices []Choice          // empty when Skipped, otherwise >= 1
	Chosen  int
}
func (s Suggestion) Ambiguous() bool        // len(Choices) > 1
func (s Suggestion) Choose(i int) Suggestion // i wraps modulo len(Choices); no-op when Choices is empty

// internal/deckbuilder/usecase/ports.go
type Dictionary interface {
	// Lookup returns every entry spelled lemma, ignoring case, in dump order.
	// It never returns an empty slice: no entry is lexicon.ErrNotFound.
	Lookup(ctx context.Context, lemma string) ([]lexicon.Word, error)
}
// Completer is an optional capability of a Dictionary.
type Completer interface {
	Complete(ctx context.Context, text string, limit int) ([]lexicon.Match, error)
}
type Service interface {
	PreviewWord(ctx context.Context, lemma string) ([]deckbuilder.Variant, error)
	AddNote(ctx context.Context, deck flashcard.DeckName, note flashcard.Note) (uint64, error)
	Complete(ctx context.Context, text string) ([]deckbuilder.Completion, error)
	ScanDeck(ctx context.Context, deck flashcard.DeckName) ([]deckbuilder.Suggestion, error)
	Apply(ctx context.Context, suggestions []deckbuilder.Suggestion) (updated, skipped int, err error)
	Decks(ctx context.Context) ([]flashcard.DeckName, error)
}
```

`AddWord` is removed from `Service`, `service` and `FakeService`. `FakeDictionary.LookupFunc` returns `([]lexicon.Word, error)`; add `FakeCompleter` (a `FakeDictionary` plus `CompleteFunc`) and `FakeService.CompleteFunc`.

- [ ] **Step 1: Write `internal/deckbuilder/suggestion_test.go`**

`TestChooseWraps`: a suggestion with choices `A`, `B`; `Choose(1)` gives `Chosen == 1`, `Front/Fields/Preview` of `B`; `Choose(2)` gives `A` again; `Choose(-1)` gives `B`. `TestChooseSkipped`: `Suggestion{Skipped: true}.Choose(3)` is unchanged. `TestAmbiguous`: false for 0 and 1 choices, true for 2.

- [ ] **Step 2: Run `go test ./internal/deckbuilder/` — expect a compile failure.**

- [ ] **Step 3: Add the types and methods above.**

- [ ] **Step 4: Make the rest compile with the smallest change (later tasks replace it):**
  - `wiktextract.Client.Lookup` and `wiktionary.Client.Lookup` wrap their single result in a one-element slice.
  - `service.PreviewWord` returns one preselected `Variant` built from `words[0]`; `service.Complete` returns `nil, nil`; `ScanDeck` uses `words[0]` and fills `Front` and a single `Choice`.
  - `internal/tui`: `previewDoneMsg` keeps its `note` field, filled from `variants[0].Note`.
  - `mobile.App.Preview` returns the first variant's note.
  - Fix the affected tests to the new signatures without changing what they assert.

- [ ] **Step 5: Run `go build ./... && go test ./... && go vet ./... && task mobile:check`** — all pass.

---

### Task 2: SQLite dictionary — schema 2, all entries, completions

**Files:**
- Modify: `internal/lexicon/wiktextract/parse.go`, `parse_test.go`, `sqlite.go`, `sqlite_test.go`, `client.go`, `client_test.go`, `cmd/wikt-import/main.go`, `cmd/wikt-import/main_test.go`
- Create: `internal/lexicon/wiktextract/complete.go`, `complete_test.go`

**Interfaces:**
- Consumes: `lexicon.Word.ProperName`, `lexicon.Match` (Task 1).
- Produces:

```go
func Open(path string) (*Client, error)       // SQLite only
func OpenSQLite(path string) (*Client, error) // same as Open (kept for mobile/)
func (c *Client) Lookup(ctx context.Context, lemma string) ([]lexicon.Word, error)
func (c *Client) Complete(ctx context.Context, text string, limit int) ([]lexicon.Match, error)
func (c *Client) Len() int   // number of entries (rows)
func (c *Client) Close() error
```

Decisions:
- `schemaVersion = 2`. Table `words(id INTEGER PRIMARY KEY, lemma TEXT NOT NULL, folded TEXT NOT NULL, data TEXT NOT NULL)` — no `UNIQUE`; index `words_folded ON words (folded, id)`. `SQLiteWriter.Add` stores every word (plain `INSERT`).
- `ParseEntry` sets `ProperName: e.Pos == "name"`; such entries keep `PartOfSpeech == lexicon.Unknown`.
- `Lookup`: `SELECT data FROM words WHERE folded = ? ORDER BY id`.
- A non-SQLite file is rejected by `Open` with: `wiktextract: <path> is not an SQLite dictionary — convert it with: go run ./cmd/wikt-import -compact -in <path> -out data/de-compact.sqlite`. The in-memory JSONL reader (`openJSONL`, the `exact`/`folded` maps) is deleted.
- `wikt-import`: drop the `seen` map; every kept entry is written. JSONL output and `-compact` stay.
- `Complete(text, limit)`: `text` is folded; fewer than 2 runes → `nil, nil`. Result is grouped by exact spelling (`Schmuck` and `schmuck` are two matches) and ordered:
  1. folded spelling equals folded text;
  2. distance 1;
  3. prefix completions;
  4. distance 2 (only when text has ≥ 6 runes);
  within a group by rune length, then by folded spelling, then a spelling whose entries are all `ProperName` after one that has an ordinary entry. A spelling appears once, in its first group. At most `limit` matches.
- Prefix completions come from the index: `folded >= ?1 AND folded < ?2` with the upper bound built in Go (text with its last rune incremented), ordered by `length(folded), folded, id` — no `LIKE`/`GLOB`, so `%`, `_`, `*` are ordinary characters.
- Near-misses: at `Open`, a goroutine reads `SELECT DISTINCT lemma, folded FROM words` into a slice. `Complete` scans it with a banded Levenshtein that stops at the threshold and skips spellings whose rune length differs from the text's by more than the threshold. Until the load finishes, `Complete` returns prefix completions and exact matches only. `Close` cancels the load and waits for the goroutine.
- The entries of the chosen spellings are fetched with one query per match (`WHERE lemma = ? ORDER BY id`).

- [ ] **Step 1: Write the failing tests**

`parse_test.go` — `TestParseEntryProperName`: a line with `"pos":"name"` gives `ProperName == true`, `PartOfSpeech == lexicon.Unknown`; the existing noun fixture gives `false`.

`sqlite_test.go` (helper `buildDict(t, words...) *Client` writes a temp SQLite file and opens it):
- `TestLookupReturnsAllEntries`: words `See`(m), `See`(f), `Seele` → `Lookup("See")` has length 2, genders masculine then feminine.
- `TestLookupIgnoresCase`: `Schmuck`(noun), `schmuck`(adj) → `Lookup("schmuck")` and `Lookup("SCHMUCK")` both return 2 in insertion order.
- `TestLookupNotFound`: `errors.Is(err, lexicon.ErrNotFound)`, nil slice.
- `TestOpenRejectsOldFormats`: a file with `PRAGMA user_version = 1` → error containing `schema version 1`; a JSONL file → error containing `is not an SQLite dictionary`.
- `TestCloseDuringLoad`: build 20 000 words, `Open` then `Close` immediately, 50 iterations; run with `-race`.

`complete_test.go` (each test waits for the spelling list via an unexported `c.loaded` channel):
- `TestCompletePrefix`: dictionary `manch`, `Manche`, `manchmal`, `mancherlei`, `Mann` → `Complete("manch", 6)` spellings `manch`, `Manche`, `manchmal`, `mancherlei` (no `Mann`: distance 2 under the 6-rune rule is not allowed for a 5-rune text).
- `TestCompleteNearMiss`: `Complete("manche", 6)` → `Manche`, `manch`, then `manchmal`, `mancherlei`… — `manch` (distance 1) precedes the completions.
- `TestCompleteTwoEdits`: dictionary `Schmuck`; `Complete("Shmukc", 6)` is empty (distance 3), `Complete("Shmuck", 6)` gives `Schmuck` (distance 1), `Complete("Schmuckk", 6)` gives `Schmuck`.
- `TestCompleteGroupsHomographs`: `See`(m), `See`(f) → one match `See` with 2 words.
- `TestCompleteLimit`: 20 words starting with `ab` → exactly 6.
- `TestCompleteUmlauts`: `Äpfel`, `über`, `Straße` → `Complete("äpf", 6)`, `Complete("ÄPFEL", 6)` and `Complete("uber", 6)` (distance 1) and `Complete("Strass", 6)` behave: first two return `Äpfel`; `uber` returns `über`; `Strass` returns `Straße` (distance 2, text has 6 runes).
- `TestCompleteOddInput`: for each of `""`, `"a"`, `"%%"`, `"__"`, `"a'b"`, `"**"` → no error; `"%%"` and `"__"` return no matches from a dictionary of plain words.
- `TestCompleteBeforeLoad`: with the load blocked (test hook), `Complete("manch", 6)` returns the prefix matches.

`cmd/wikt-import/main_test.go` — `TestImportKeepsHomographs`: raw input with two `See` lemma entries and one form-of entry → output holds 2 words.

- [ ] **Step 2: Run `go test ./internal/lexicon/wiktextract/ ./cmd/wikt-import/` — expect failures.**

- [ ] **Step 3: Implement as decided above.** `complete.go` holds `Complete`, the loader, and `func withinDistance(a, b []rune, max int) (int, bool)`.

- [ ] **Step 4: Run `go test -race ./internal/lexicon/wiktextract/ ./cmd/wikt-import/`** — pass.

- [ ] **Step 5: Run `go build ./... && go vet ./internal/lexicon/... ./cmd/wikt-import/ && gofmt -l internal/lexicon cmd/wikt-import`** — builds, no output.

---

### Task 3: Use cases — ranking, narrowing, merging, completions

**Files:**
- Create: `internal/deckbuilder/usecase/candidates.go`, `candidates_test.go`
- Modify: `internal/deckbuilder/usecase/service.go`, `translate.go`, `usecase_test.go`

**Interfaces:**
- Consumes: Task 1 types and ports.
- Produces: the `Service` behavior of the spec sections «Поиск и порядок кандидатов», «Добавление слова» (narrowing only), «Сканирование deck», «Подсказки при вводе» (gloss).

Decisions:

```go
// hints are what a card front or typed text says beyond the lemma.
type hints struct {
	genders   []lexicon.Gender // from der/die/das/ein/eine; nil when no article
	reflexive bool             // "sich" before or after the lemma
}
func parseFront(front string) (lemma string, h hints) // extractLemma stays as its lemma half
func narrow(words []lexicon.Word, lemma string, h hints, scan bool) []lexicon.Word
func rank(words []lexicon.Word, lemma string) []lexicon.Word
func variants(words []lexicon.Word) []deckbuilder.Variant
func gloss(words []lexicon.Word) string
```

- Article → genders: `der` masculine; `die` feminine; `das` neuter; `ein` masculine, neuter; `eine` feminine.
- `narrow` applies filters in this order, each only if it leaves at least one word: (scan only) drop `ProperName` when an ordinary word exists; article → nouns with a listed gender; `sich` → verbs; (scan only) exact-case spelling equal to `lemma`.
- `rank` is stable: ordinary before `ProperName`; exact-case spelling before other case; dump order.
- `variants`: build a note per word with `translate`; group notes by `Front` keeping first-appearance order. A group of one keeps its note. In a larger group, identical `Back`s collapse; if more than one distinct `Back` remains, the merged `Back` is the blocks joined by a blank line, each block's first line prefixed `1. `, `2. `, … `Preselected`: true for a variant with an ordinary word; for an all-`ProperName` variant true only when no ordinary variant exists.
- `PreviewWord`: `parseFront` → `Lookup` → `narrow(scan=false)` → `rank` → `variants`.
- `ScanDeck`: per note `parseFront` → `Lookup` → `narrow(scan=true)` → `rank` → `variants`; one `Choice{Front, Fields: {"Back": back}, Preview: back}` per variant, `Chosen = 0`, mirrors filled. Lookup errors skip as today.
- `Complete(ctx, text)`: lemma = `parseFront(text)`; fewer than 2 runes → `nil, nil`; dictionary is not a `Completer` → `nil, nil`; else `Complete(ctx, lemma, 6)` mapped to `Completion{Lemma, Gloss: gloss(words)}`.
- `gloss`: per word, its `Russian` joined by `, `, or the first `Definitions` line when it has none; words joined by `; `; empty parts and duplicates dropped.

- [ ] **Step 1: Write the failing tests** (`candidates_test.go` table tests, `usecase_test.go` through `NewService` with fakes)

- `TestParseFront`: `"der See"` → `See`, masculine; `"eine Bank"` → `Bank`, feminine; `"ein Haus"` → `Haus`, masculine+neuter; `"sich freuen"` and `"entspannen sich"` → reflexive; `"Bauer n"` → `Bauer`, no hints; `"essen"` → no hints.
- `TestNarrowArticle`: `See`(m), `See`(f) with hints masculine → 1 word, masculine. With hints neuter (matches nothing) → both stay.
- `TestNarrowSich`: `freuen`(verb), `Freuen`(noun) with `reflexive` → the verb only.
- `TestNarrowScanDropsNamesAndCase`: `Schmuck`(noun), `Schmuck`(name), `schmuck`(adj), lemma `Schmuck`: `scan=true` → the noun only; `scan=false` → all three.
- `TestRank`: input `schmuck`(adj), `Schmuck`(name), `Schmuck`(noun), lemma `schmuck` → adj, noun, name.
- `TestVariantsSeparateFronts`: `See`(m), `See`(f) → fronts `der See`, `die See`, both preselected.
- `TestVariantsMergeSameFront`: `Bank`(f, plural `Bänke`, ru `скамья`), `Bank`(f, plural `Banken`, ru `банк`) → one variant, front `die Bank`, `Back` equal to `"1. скамья\nPlural: die Bänke\n\n2. банк\nPlural: die Banken"`.
- `TestVariantsCollapseIdentical`: two identical words → one variant, `Back` without numbering.
- `TestVariantsPreselectNames`: `Liebe`(noun), `Liebe`(name) → noun preselected, name not, name `ProperName == true`; `Manche`(name) alone → preselected.
- `TestPreviewWordTypedArticle`: dictionary `See`(m,f); `PreviewWord("der See")` → 1 variant `der See`; `PreviewWord("See")` → 2.
- `TestPreviewWordCaseDoesNotNarrow`: `PreviewWord("schmuck")` over `Schmuck`(noun), `schmuck`(adj) → 2 variants, `schmuck` first.
- `TestScanAmbiguous`: note front `See` → suggestion with 2 choices, `Ambiguous()`, `Front == "der See"`, `Fields["Back"]` of the first; note front `die See` → 1 choice.
- `TestScanNotFound`: unchanged behavior, `Skipped`, `Reason == "not found"`, no choices.
- `TestApplyUsesChosen`: `Apply` of `sg.Choose(1)` updates the note with the second choice's `Back`.
- `TestCompleteGloss`: fake completer returns `See` with words (ru `озеро`), (ru `море`) and `manchenorts` (no ru, definition `an manchen Orten`) → `{See, "озеро; море"}`, `{manchenorts, "an manchen Orten"}`.
- `TestCompleteShortText`: `Complete("")`, `Complete("a")`, `Complete("der ")` → nil, and the completer is not called.
- `TestCompleteWithoutCompleter`: a plain `FakeDictionary` → nil, nil.
- `TestCompleteStripsArticle`: `Complete("der Se")` calls the completer with `Se` and limit `6`.

- [ ] **Step 2: Run `go test ./internal/deckbuilder/...` — expect failures.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run `go test ./internal/deckbuilder/... && go vet ./internal/deckbuilder/... && gofmt -l internal/deckbuilder`** — pass, no output.

---

### Task 4: TUI — completion block, variants screen, scan variant switch

**Files:**
- Create: `internal/tui/completions.go`, `completions_test.go`, `variants.go`, `variants_test.go`
- Modify: `internal/tui/model.go`, `commands.go`, `keys.go`, `actions.go`, `buttons.go`, `mouse.go`, `scanlist.go`, `lists.go` and their tests

**Interfaces:**
- Consumes: `Service.PreviewWord` → `[]deckbuilder.Variant`, `Service.Complete`, `Suggestion.Choices/Choose/Ambiguous` (Task 1). Test against `usecasetest.FakeService`; do not depend on Tasks 2–3 being finished.
- Produces: no API for other tasks.

Decisions:
- New state `stateAddVariants` between `stateAddLoading` and `stateAddSaving`. One variant → `stateAddPreview` exactly as today.
- Messages: `previewDoneMsg{variants []deckbuilder.Variant}`; `completeMsg{text string; items []deckbuilder.Completion}`; `completeErrMsg` is not needed — a completion error yields no block. `addBatchDoneMsg{results []addResult}` with `addResult{front string; id uint64; err error}`.
- Completions: every change of the input text issues `completeCmd(svc, text)`; `completeMsg` is applied only when `m.state == stateAddInput` and `msg.text` equals the current input. Rows render under the input, lemma column then gloss, truncated to the window width. `down`/`up` move a highlight (none by default; `up` from the first row clears it); `enter` with a highlight sets the input to that lemma and starts the lookup; `enter` without one looks up the typed text; a tap on a row does the same as highlight + `enter`. Editing the text clears the highlight.
- Variants screen: title `<typed word> — N variants`; one row per variant `[x] <front>  <first line of back>`, a proper name marked `(name)`; rows start checked per `Preselected`. `space` or tap toggles; `up`/`down` move; `e` or `Edit` opens the existing editor on the cursor row and `ctrl+s` returns to this screen with the edited note; `enter` or `Add (N)` adds the checked notes one after another in list order and does nothing when N is 0; `esc` or `Cancel` returns to the input keeping the typed word.
- Result screen after a batch: `Added N of M` plus one line per failed card with its front and error; a single-card add shows what it shows today.
- Scan list: an ambiguous row is unchecked by default and shows `? k/n` and the choice's `Front` before the preview; `v` or the `Variant` button (shown only when the cursor row is ambiguous) replaces the row with `Choose(Chosen+1)`. Unchecked ambiguous rows count as skipped in the summary.
- Touch rules of the spec section «Сенсорный экран» apply to the new rows and buttons (tap counted on release on the same element).

- [ ] **Step 1: Write the failing tests** (style of the existing `*_test.go`: drive `Update` with key and mouse messages, assert on state and view)

- `TestCompletionsShown`: typing `manch` issues a command; feeding `completeMsg{"manch", 3 items}` renders 3 rows with lemma and gloss.
- `TestStaleCompletionDropped`: input is `manch`, `completeMsg{"manc", …}` leaves the block unchanged; in `stateAddLoading` any `completeMsg` is ignored.
- `TestCompletionEnterLooksUpHighlighted`: `down`, `enter` → input equals the first lemma, state `stateAddLoading`.
- `TestCompletionEnterWithoutHighlight`: `enter` looks up the typed text.
- `TestCompletionTap`: a tap on the second row looks up its lemma.
- `TestNoCompletionsNoBlock`: `completeMsg` with no items renders no block and `down` does nothing.
- `TestSingleVariantGoesToPreview`: `previewDoneMsg` with one variant → `stateAddPreview`.
- `TestVariantsScreen`: two variants (second not preselected) → `stateAddVariants`, button label `Add (1)`; `down`, `space` → `Add (2)`.
- `TestVariantsAddAll`: `enter` issues adds in order; `addBatchDoneMsg` with two ids → result shows `Added 2 of 2`.
- `TestVariantsPartialFailure`: results `{id 5}`, `{err duplicate}` → result shows `Added 1 of 2` and the failed front with the error.
- `TestVariantsAddDisabledWhenNoneChecked`: uncheck all, `enter` → state unchanged, no command.
- `TestVariantsEditReturns`: `e`, change the back, `ctrl+s` → back in `stateAddVariants`, the row shows the edited text.
- `TestVariantsCancelKeepsWord`: `esc` → `stateAddInput`, input still holds the word.
- `TestScanAmbiguousRow`: a suggestion with 2 choices is unchecked, shows `? 1/2`; `v` → `? 2/2` and the second front; `space` checks it; apply sends the second choice's fields.
- `TestScanVariantButtonOnlyWhenAmbiguous`: the `Variant` button is absent when the cursor row has one choice.

- [ ] **Step 2: Run `go test ./internal/tui/` — expect failures.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run `go test ./internal/tui/ && go vet ./internal/tui/ && gofmt -l internal/tui`** — pass, no output.

---

### Task 5: `mobile/` facade

**Files:**
- Modify: `mobile/mobile.go`, `mobile/mobile_test.go`

**Interfaces:**
- Consumes: Task 1 `Service`.
- Produces (Java package `ankideutsch.mobile`, used by Task 6):

```go
func (a *App) Preview(lemma string) (*Variants, error) // nil, nil when the word is not found
func (a *App) Complete(text string) (*Completions, error) // never nil on success; Len 0 when none

type Variants struct{ /* unexported */ }
func (v *Variants) Len() int
func (v *Variants) Get(i int) *Variant // nil when out of range
type Variant struct {
	Note        *Note
	Preselected bool
	ProperName  bool
}

type Completions struct{ /* unexported */ }
func (c *Completions) Len() int
func (c *Completions) Get(i int) *Completion // nil when out of range
type Completion struct{ Lemma, Gloss string }

type Suggestion struct {
	NoteID   int64
	Lemma    string
	Front    string
	Preview  string
	Skipped  bool
	Reason   string
	Selected bool // starts true only when !Skipped and there is exactly one choice
	// unexported: choices, chosen
}
func (s *Suggestion) ChoiceCount() int // 0 when skipped
func (s *Suggestion) Chosen() int
func (s *Suggestion) Choose(i int)     // wraps; updates Front and Preview; Apply writes this choice
```

`App.Apply` writes the chosen choice of each selected, non-skipped suggestion.

- [ ] **Step 1: Write the failing tests** in `mobile_test.go` (existing `wire` + fake dictionary/store helpers)

- `TestPreviewVariants`: dictionary `See`(m,f) → `Len() == 2`, fronts `der See`, `die See`, both `Preselected`; `Get(2) == nil`.
- `TestPreviewNotFound`: `nil, nil`.
- `TestCompleteOffline`: a fake dictionary that completes → lemmas and glosses in order; a dictionary without completion → `Len() == 0`, no error.
- `TestScanChoices`: note front `See` → `ChoiceCount() == 2`, `Selected == false`, `Front == "der See"`; after `Choose(1)` `Front == "die See"`, `Chosen() == 1`; `Choose(2)` wraps to 0.
- `TestApplyChosenChoice`: select the suggestion after `Choose(1)` → the store receives the second choice's `Back`.
- `TestScanSingleChoiceSelected`: one candidate → `Selected == true`, `ChoiceCount() == 1`.

- [ ] **Step 2: Run `go test ./mobile/` — expect failures.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run `go test ./mobile/ && go vet ./mobile/ && task mobile:check && gofmt -l mobile`** — pass, no output.

---

### Task 6: Android app

Runs after Tasks 2, 3 and 5.

**Files:**
- Modify: `android/app/src/main/kotlin/io/github/uroborosq/ankideutsch/core/Core.kt`, `core/GoCore.kt`, `ui/Screen.kt`, `ui/MainViewModel.kt`, `ui/Screens.kt`, `dict/DictionaryDownloader.kt`
- Modify tests: `android/app/src/test/kotlin/io/github/uroborosq/ankideutsch/ui/MainViewModelTest.kt`, `dict/DictionaryDownloaderTest.kt`

**Interfaces:**
- Consumes: Task 5 Go API.
- Produces:

```kotlin
data class Variant(val card: Card, val preselected: Boolean, val properName: Boolean)
data class Completion(val lemma: String, val gloss: String)
/** [choiceCount] > 1 means ambiguous; [choice] is the index shown. */
data class ScanItem(
    val lemma: String, val front: String, val preview: String,
    val skipped: Boolean, val reason: String,
    val choiceCount: Int, val choice: Int,
)
interface ScanSession {
    val items: List<ScanItem>
    /** Switches item [index] to its next choice and returns the updated item. */
    fun nextChoice(index: Int): ScanItem
    fun apply(selected: Set<Int>): ApplyOutcome
}
interface Core {
    val offline: Boolean
    fun decks(): List<String>
    /** Every card the word would produce; empty when the dictionary has no entry. */
    fun preview(lemma: String): List<Variant>
    /** Suggestions for a partly typed word; empty when there are none or lookups are online. */
    fun complete(text: String): List<Completion>
    fun add(deck: String, card: Card): Long
    fun scan(deck: String): ScanSession
    fun close()
}
```

Decisions:
- `Screen.Input` gains `completions: List<Completion> = emptyList()`. New `Screen.Variants(deck, word, variants: List<Variant>, selected: Set<Int>, busy: Boolean = false)`. `Screen.Editor` gains `variantIndex: Int? = null` — when set, saving returns to `Variants` with that card replaced. New `Screen.AddDone` is not added: the batch result is a `Notice` on `Input` (`Added 2 of 2`, or `Added 1 of 2 — die See: <error>` as an error notice).
- View model: `onWordChange` requests completions on the IO dispatcher and applies a reply only if the screen is still `Input` with the same word and not busy; `onCompletionPick(lemma)` sets the word and looks it up. One variant → `Preview` as today. Initial `ScanList.selected` holds the items with `!skipped && choiceCount == 1`. `onNextChoice(index)` replaces the item.
- `Screens.kt`: completion rows under the text field (lemma, gloss), tappable; a variants list with checkboxes, `Add (N)` disabled at 0, `Edit` per row, `Cancel`; a scan row with more than one choice shows `k/n`, the front and a `Variant` button. No logic in composables.
- `DictionaryDownloader`: URL tag `dictionary-v2`.
- An installed schema-1 dictionary must leave the app online with the download offered (already how `mobile.newDictionary` falls back); add a view-model test only if the current tests do not cover a `Core` with `offline == false` after a dictionary is present.

- [ ] **Step 1: Write the failing tests** in `MainViewModelTest.kt` (extend the existing fake `Core`)

- `completions appear for the typed word`
- `stale completions are ignored` — reply for `manc` after the word became `manch`; reply arriving while busy
- `picking a completion looks the word up`
- `single variant opens the preview`
- `several variants open the variants screen with preselection`
- `toggling a variant changes the selection`
- `adding variants adds each selected card` — fake `add` records fronts in order
- `VariantsPartialFailure` → name it `adding variants reports a partial failure`: second `add` throws; notice is an error and names the failed front; the first card was added
- `add does nothing when no variant is selected`
- `editing a variant returns to the variants screen`
- `ambiguous scan items start unselected`
- `next choice replaces the scan item`
- `DictionaryDownloaderTest`: the URL ends with `/dictionary-v2/de-compact.sqlite.gz`

- [ ] **Step 2: Rebuild the Go library so `GoCore` compiles against the new API:** run `task mobile:aar` (if the Android SDK/NDK is unavailable, stop and report — do not hand-edit the `.aar`).
- [ ] **Step 3: Run `task android:test` — expect the new tests to fail.**
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run `task android:test`** — pass.

---

### Task 7: SQLite on the desktop, docs, real-dictionary check

Runs last.

**Files:**
- Modify: `cmd/anki/main.go`, `Taskfile.yml`, `packaging/arch/PKGBUILD`, `README.md`, `CLAUDE.md`, `docs/functional-spec.md`, `docs/implementation-plan.md`, `data/.gitignore` (only if `.sqlite` is not ignored)
- Create: `internal/lexicon/wiktextract/real_test.go`

**Interfaces:** consumes everything above; produces nothing.

Decisions:
- Default dictionary path: `data/de-compact.sqlite` (`defaultDictPath` in `cmd/anki/main.go`; the `-dict` help text says "offline dictionary (SQLite from wikt-import)").
- `task dict` writes `data/de-compact.sqlite`; `task package:arch` precondition and `PKGBUILD` (`_dict`, `-X main.defaultDictPath=/usr/share/$pkgname/de-compact.sqlite`, `install` line) follow.
- `.github/workflows/release.yml` is **not** changed: it keeps copying `dictionary-v1` for app 0.1.0.
- `real_test.go`: `TestRealDictionary` is skipped unless `ANKI_DICT` names a file. It asserts on that dictionary: `Lookup("See")` has a masculine and a feminine noun; `Lookup("schmuck")` has an adjective `schmuck` and a noun `Schmuck`; `Lookup("essen")` has a verb and a noun; `Lookup("Manche")` is one `ProperName`; `Complete("manche", 6)` contains `manch`; `Complete("manch", 6)` starts with `manch`; and each of 200 `Complete` calls on 6-rune inputs returns in under 50 ms on average (log the average).
- Docs: `functional-spec.md` — scenarios «добавление слова», «сканирование», «Источник данных», TUI screens, touch table (new rows: completion rows, variants screen, `Variant` button), Android section. `implementation-plan.md` — `wiktextract` (schema 2, SQLite only, completions), ports, use cases, TUI state machine, `mobile/`, Kotlin. `README.md` and `CLAUDE.md` — `.sqlite` everywhere the desktop dictionary is named, the `dictionary-v2` tag and the upload command for it. State in README that publishing `dictionary-v2` is a manual step.

- [ ] **Step 1: Write `real_test.go`; run `go test ./internal/lexicon/wiktextract/ -run TestRealDictionary -v`** — expect SKIP.
- [ ] **Step 2: Change the default path, Taskfile, PKGBUILD.**
- [ ] **Step 3: Build the dictionary from the dump already downloaded** (do not download again):
  `go run ./cmd/wikt-import -in /tmp/claude-1000/s/443969493925/scratchpad/dump/kaikki-Deutsch.jsonl.gz -out data/de-compact.sqlite`, then `gzip -9 -k -f data/de-compact.sqlite`. If the dump is gone, run `task dict`.
- [ ] **Step 4: Run `ANKI_DICT=data/de-compact.sqlite go test ./internal/lexicon/wiktextract/ -run TestRealDictionary -v`** — pass; report the logged average.
- [ ] **Step 5: Update the docs.**
- [ ] **Step 6: Run `go build ./... && go test -race ./... && go vet ./... && gofmt -l . && task mobile:check && task android:test`** — all pass, `gofmt` prints nothing.
- [ ] **Step 7: Check that the desktop binary opens the real dictionary:** `go build -o /tmp/claude-1000/s/443969493925/scratchpad/anki ./cmd/anki` succeeds, and `TestRealDictionary` (Step 4) opened the same file through `wiktextract.Open`. Do not start the TUI: it needs a terminal and would hang.
