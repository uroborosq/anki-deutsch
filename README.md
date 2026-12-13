# anki-deutsch

A colorful terminal UI that turns German words into rich Anki flashcards. Type a
word — it looks up the grammar (gender, plural, Partizip II, comparison forms, …)
and a Russian translation in Wiktionary, builds a card, and writes it into your
local Anki deck through the [AnkiConnect](https://git.sr.ht/~foosoft/anki-connect)
add-on.

## Features

- **Two cards per word** — every added word can be reviewed German → Russian and
  Russian → German.
- **Add a word** — enter a German word, preview the generated card, confirm, repeat.
  While you type, the offline dictionary suggests spellings with a short Russian
  translation (completions of what you typed, and near-misses like `Shmuck` ->
  `Schmuck`). A spelling with several entries (`See`, `schmuck`/`Schmuck`,
  `essen`/`Essen`) offers a choice and each ticked entry becomes its own card.
- **Scan a deck** — walk existing cards, find incomplete ones (no translation or
  missing the grammar expected for their part of speech) and fill in only the
  missing fields without touching what's already there.
- **Two interchangeable dictionary sources** behind one model:
  - **Live German Wiktionary** (`de.wiktionary.org`) — no key, always fresh, one
    HTTP request per word (rate-limited by Wikimedia on bulk adds).
  - **Offline kaikki.org dump** — a compact SQLite dictionary built once from the
    `dewiktionary` dump. Zero network, zero rate limits — the right choice for
    adding many words.
- **Meaningful color** — status (success/error/skipped), gender (der/die/das),
  and UI accents. Degrades to monochrome on non-TTY or under `NO_COLOR`.
- **Touch-friendly** — every action is a tappable button, so the TUI works on a
  touch screen with a simple on-screen keyboard (no Ctrl/Esc/Tab needed). Needs a
  terminal that reports touch as mouse clicks (e.g. alacritty ≥ 0.14); hold Shift
  to select text with the mouse.

## Card format

Notes use the app's own note type `anki-deutsch` (fields `Front`, `Back`,
`Translation`), tags `german`, `auto`. The app creates the note type on the first
add, the same one on the desktop and on Android; there is nothing to configure.
The Back is built top to bottom: **Russian translation** (the headline) → word
forms → the German gloss under a `──` separator.

Each note yields two cards:

| Card                 | Question      | Answer          |
| -------------------- | ------------- | --------------- |
| `Deutsch → Russisch` | `Front`       | `Back`          |
| `Russisch → Deutsch` | `Translation` | `Front`, `Back` |

`Translation` holds the Russian translation alone, so the reverse question does
not give the answer away through the word forms. A word without a Russian
translation gets only the forward card; fill in `Translation` later and Anki adds
the reverse card. The editor shows the field, and a card written by hand
(`Manual`) uses its Back as the reverse question unless you type another.

Things to know:

- **Sync before the second device's first add.** Desktop and Android each create
  the note type when it is missing. Add a word on one device, sync, and only then
  add on the other; otherwise the collection ends up with two note types and Anki
  renames one of them. The app keeps using the one named exactly `anki-deutsch`.
- **Older notes stay one-way.** Notes created before this (`Простая`, `Basic`,
  `Basic (anki-deutsch)`) are not converted, and the duplicate check does not see
  them: a word that exists only as an old note can be added again.
- A note type named `anki-deutsch` that lacks one of the three fields is never
  modified; adding fails with `note type "anki-deutsch" lacks field "…"`.

| Part of speech | Front      | Back (top → bottom)                                  |
| -------------- | ---------- | ---------------------------------------------------- |
| Noun           | `das Obst` | `фрукты` · `Plural: die …` · `──` · German gloss     |
| Verb           | `lernen`   | translation · `Partizip II: … · Hilfsverb: …` · `──` |
| Adjective      | `schön`    | translation · comparative/superlative · `──` · gloss |

## Requirements

- Go 1.25
- Anki running with the **AnkiConnect** add-on (local HTTP API at
  `http://localhost:8765`).
- Internet access to German Wiktionary (only when using the live source).

## Usage

Build and run the TUI:

```sh
go run ./cmd/anki
```

It runs with no flags, defaulting to the offline dictionary at `data/de-compact.sqlite`
and falling back to the live Wiktionary API if that file is absent.

### Flags

| Flag     | Default                  | Meaning                                                  |
| -------- | ------------------------ | -------------------------------------------------------- |
| `-anki`  | `http://localhost:8765`  | AnkiConnect base URL                                     |
| `-deck`  | `DEUTSCH`                | Target deck (skips the deck picker when set)            |
| `-dict`  | `data/de-compact.sqlite` | Offline SQLite dictionary; falls back to the live API if absent |

To force the live source, point `-dict` at nothing:

```sh
go run ./cmd/anki -dict ""
```

## Offline dictionary (optional)

The offline source avoids Wikimedia's `HTTP 429` on bulk adds.

```sh
task dict
```

downloads the kaikki.org `dewiktionary` Deutsch dump (gzipped), compacts it into
`data/de-compact.sqlite` and deletes the raw dump. `cmd/anki` picks that file up
automatically.

The same by hand, e.g. from a dump you already have (`.jsonl`, `.gz` and `.bz2`
inputs are accepted; the uncompressed dump is ~3.1 GB):

```sh
go run ./cmd/wikt-import -in kaikki.org-dictionary-Deutsch.jsonl -out data/de-compact.sqlite
```

The dictionary is SQLite (schema version 2) on both desktop and Android: queried
on demand, one row per dictionary entry, so a spelling with several entries
(`See` as masculine and feminine noun) returns all of them. Only the list of
spellings used for near-miss suggestions is read into memory, in the background
after start. A `-out` file with another suffix gets an intermediate JSONL dump,
which `cmd/anki` does not read; convert it without the 3 GB download:

```sh
go run ./cmd/wikt-import -compact -in de-compact.jsonl -out data/de-compact.sqlite
```

`-compact` is only for a JSONL written by this version of `wikt-import`. A JSONL
from an older version has one entry per lemma (no homographs, no proper-name
flag), so converting it gives a dictionary without them: rebuild it from the dump
with `task dict` instead.

## Arch Linux package

`task package:arch` builds a pacman package from the current checkout into
`packaging/arch/` (via `packaging/arch/PKGBUILD` and `makepkg`) and installs it
right away (`makepkg -i`, asks for the sudo password). It bundles the
offline dictionary, so build `data/de-compact.sqlite` first (`task dict`).

```sh
task package:arch
anki-deutsch
```

The package installs the binary as `/usr/bin/anki-deutsch` (not `anki`, to avoid
clashing with Anki itself) and the dump as
`/usr/share/anki-deutsch/de-compact.sqlite`; the binary's `-dict` default points
there. Extra `makepkg` flags go after `--`, e.g. `task package:arch -- --nocheck`.

## Android

`android/` holds a native app (Kotlin, Jetpack Compose) with the same two modes.
It reuses the Go core through `gomobile bind` (package `mobile/`) and stores cards
in **AnkiDroid** on the phone instead of AnkiConnect, so AnkiDroid must be
installed; the app asks for access to its collection on first start.

```sh
task mobile:check   # verify the mobile API binds (gobind; no Android SDK needed)
task android:test   # JVM unit tests of the app
task android:apk    # build the Go core + android/app/build/outputs/apk/debug/app-debug.apk
adb install -r android/app/build/outputs/apk/debug/app-debug.apk
```

Toolchain: a JDK 17–21 for Gradle (`ANDROID_JAVA_HOME`, default
`/usr/lib/jvm/java-21-openjdk`), Gradle itself (no wrapper is checked in), the
Android SDK (platform 37.2, build-tools 37.0.0) and NDK with `ANDROID_HOME` and
`ANDROID_NDK_HOME` set. On Arch: `pacman -S gradle jdk21-openjdk` plus the AUR
packages `android-sdk-cmdline-tools-latest android-sdk-platform-tools
android-sdk-build-tools android-platform android-ndk`. `gomobile`/`gobind` are
pinned as module tools in `go.mod` — no global install.

### Releases

Ready-made APKs are attached to the GitHub releases: `arm64-v8a` for phones,
`universal` if unsure. A release is cut by pushing a tag — from any machine, no
Android toolchain needed:

```sh
git tag v0.2.0 && git push origin v0.2.0
```

`.github/workflows/release.yml` then builds the Go core and the app, signs the
APKs with the release key stored in the repository secrets (`KEYSTORE_BASE64`,
`KEYSTORE_PASSWORD`) and publishes the release. All releases share that key and
the version code grows with the tag, so each one installs over the previous
without uninstalling. **Keep a backup of the key** (`release.jks` and its
password): if it is lost, existing installs can never be updated again, only
reinstalled.

To build signed APKs locally instead, put `storeFile`, `storePassword`,
`keyAlias` and `keyPassword` into `android/keystore.properties` (git-ignored) and
run `task android:release`.

The offline dictionary is not part of the APK. The app looks words up in live
Wiktionary until you tap *Download offline dictionary*, which fetches
`de-compact.sqlite.gz` (~16 MB, ~75 MB unpacked) from the release tagged
`dictionary-v2` (the number is the dictionary's schema version). To refresh it from a newer kaikki dump:

```sh
curl -Lo data/kaikki-Deutsch.jsonl.gz https://kaikki.org/dewiktionary/Deutsch/kaikki.org-dictionary-Deutsch.jsonl.gz
go run ./cmd/wikt-import -in data/kaikki-Deutsch.jsonl.gz -out data/de-compact.sqlite
gzip -9 -k -f data/de-compact.sqlite
gh release upload dictionary-v2 data/de-compact.sqlite.gz --clobber
```

The tag names the dictionary's schema version: a build that reads a different
schema needs a new tag (and a new URL in `DictionaryDownloader`). Publishing
`dictionary-v2` is a manual step: create the release once
(`gh release create dictionary-v2 --title "Dictionary v2" --notes "..."`) and upload
the file as above. Until it exists, a build that points at `dictionary-v2` cannot
download the dictionary. Release APKs of app 0.1.0 still read schema 1, so the
release workflow keeps copying `de-compact.sqlite.gz` from `dictionary-v1`.

Both modes were exercised on an emulator (Android 12, x86_64, AnkiDroid 2.25.3);
the app has not been run on a physical device yet. On that emulator the app
created the `anki-deutsch` note type, a note with a `Translation` got two cards,
one without got one, and a deck scan that filled `Back` and `Translation` of the
latter made AnkiDroid generate its reverse card.

## Project layout

Standard Go layout (`cmd` / `internal` / `pkg`) with a DDD split into bounded
subdomains — each owns its own model; adapters and use-cases live in subpackages.

```
cmd/anki/                 composition root: flags, wiring, run
cmd/wikt-import/          one-shot: raw kaikki dump -> compact SQLite (or intermediate JSONL)
packaging/arch/           PKGBUILD: Arch package (binary + offline dictionary)

internal/
  lexicon/                model: Word, PartOfSpeech, Gender, grammar value objects
    wiktionary/           adapter: live German Wiktionary  -> lexicon.Word
    wiktextract/          adapter: offline SQLite dictionary -> lexicon.Word
  flashcard/              model: Note, Field, Deck + completeness invariant
    anki/                 adapter: card storage via pkg/ankiconnect
    ankidroid/            adapter: card storage in AnkiDroid via a Kotlin bridge
  deckbuilder/            core model: Suggestion
    usecase/              use cases: PreviewWord, Complete, ScanDeck, Apply, Decks + ports
  tui/                    Bubble Tea UI (talks only to deckbuilder/usecase)

pkg/ankiconnect/          reusable low-level AnkiConnect HTTP client
mobile/                   Android composition root + gomobile-bindable facade
android/                  Android app (Kotlin/Compose, Gradle) on top of mobile/
```

See `docs/functional-spec.md` (what it does) and `docs/implementation-plan.md`
(how it's built) for details.

## Development

```sh
go build ./...               # build
go test ./...                # run tests
go vet ./...                 # static checks
golangci-lint run ./... --fix  # lint + gofumpt format
```
