# anki-deutsch

A colorful terminal UI that turns German words into rich Anki flashcards. Type a
word — it looks up the grammar (gender, plural, Partizip II, comparison forms, …)
and a Russian translation in Wiktionary, builds a card, and writes it into your
local Anki deck through the [AnkiConnect](https://git.sr.ht/~foosoft/anki-connect)
add-on.

## Features

- **Add a word** — enter a German word, preview the generated card, confirm, repeat.
- **Scan a deck** — walk existing cards, find incomplete ones (no translation or
  missing the grammar expected for their part of speech) and fill in only the
  missing fields without touching what's already there.
- **Two interchangeable dictionary sources** behind one model:
  - **Live German Wiktionary** (`de.wiktionary.org`) — no key, always fresh, one
    HTTP request per word (rate-limited by Wikimedia on bulk adds).
  - **Offline kaikki.org dump** — a compact JSONL built once from the
    `dewiktionary` dump. Zero network, zero rate limits — the right choice for
    adding many words.
- **Meaningful color** — status (success/error/skipped), gender (der/die/das),
  and UI accents. Degrades to monochrome on non-TTY or under `NO_COLOR`.
- **Touch-friendly** — every action is a tappable button, so the TUI works on a
  touch screen with a simple on-screen keyboard (no Ctrl/Esc/Tab needed). Needs a
  terminal that reports touch as mouse clicks (e.g. alacritty ≥ 0.14); hold Shift
  to select text with the mouse.

## Card format

Note type `Basic` (Front/Back), tags `german`, `auto`. The Back is built top to
bottom: **Russian translation** (the headline) → word forms → the German gloss
under a `──` separator.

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

It runs with no flags, defaulting to the offline dump at `data/de-compact.jsonl`
and falling back to the live Wiktionary API if that file is absent.

### Flags

| Flag     | Default                  | Meaning                                                  |
| -------- | ------------------------ | -------------------------------------------------------- |
| `-anki`  | `http://localhost:8765`  | AnkiConnect base URL                                     |
| `-deck`  | `DEUTSCH`                | Target deck (skips the deck picker when set)            |
| `-model` | `Простая`                | Anki note type for new cards                            |
| `-dict`  | `data/de-compact.jsonl`  | Offline kaikki dump; falls back to the live API if absent |

To force the live source, point `-dict` at nothing:

```sh
go run ./cmd/anki -dict ""
```

## Offline dictionary (optional)

The offline source avoids Wikimedia's `HTTP 429` on bulk adds.

1. Download the kaikki.org `dewiktionary` Deutsch dump (~3.1 GB):
   `https://kaikki.org/dewiktionary/Deutsch/kaikki.org-dictionary-Deutsch.jsonl`
2. Compact it into the form the loader reads (`.jsonl`, `.gz` and `.bz2` inputs
   are accepted):

   ```sh
   go run ./cmd/wikt-import -in kaikki.org-dictionary-Deutsch.jsonl -out data/de-compact.jsonl
   ```

3. Run `cmd/anki` — it picks up `data/de-compact.jsonl` automatically. The raw
   dump can be deleted afterward.

The compact dump comes in two formats, chosen by the `-out` suffix and detected
automatically when read:

- `.jsonl` — loaded into memory at startup (the desktop default);
- `.sqlite` / `.db` — queried on demand, nothing is loaded up front. This is what
  the Android app uses.

An existing JSONL dump converts without the 3 GB download:

```sh
go run ./cmd/wikt-import -compact -in data/de-compact.jsonl -out data/de-compact.sqlite
```

## Arch Linux package

`task package:arch` builds a pacman package from the current checkout into
`packaging/arch/` (via `packaging/arch/PKGBUILD` and `makepkg`) and installs it
right away (`makepkg -i`, asks for the sudo password). It bundles the
offline dictionary, so build `data/de-compact.jsonl` first (see above).

```sh
task package:arch
anki-deutsch
```

The package installs the binary as `/usr/bin/anki-deutsch` (not `anki`, to avoid
clashing with Anki itself) and the dump as
`/usr/share/anki-deutsch/de-compact.jsonl`; the binary's `-dict` default points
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
Android SDK (platform 37, build-tools 37.0.0) and NDK with `ANDROID_HOME` and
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
`de-compact.sqlite.gz` (~18 MB, ~73 MB unpacked) from the release tagged
`dictionary-v1`. To refresh it from a newer kaikki dump:

```sh
curl -Lo data/kaikki-Deutsch.jsonl.gz https://kaikki.org/dewiktionary/Deutsch/kaikki.org-dictionary-Deutsch.jsonl.gz
go run ./cmd/wikt-import -in data/kaikki-Deutsch.jsonl.gz -out data/de-compact.sqlite
gzip -9 -k -f data/de-compact.sqlite
gh release upload dictionary-v1 data/de-compact.sqlite.gz --clobber
```

The tag names the dictionary's schema version: a build that reads a different
schema needs a new tag (and a new URL in `DictionaryDownloader`).

Both modes were exercised on an emulator (Android 12, x86_64, AnkiDroid 2.25.3);
the app has not been run on a physical device yet.

## Project layout

Standard Go layout (`cmd` / `internal` / `pkg`) with a DDD split into bounded
subdomains — each owns its own model; adapters and use-cases live in subpackages.

```
cmd/anki/                 composition root: flags, wiring, run
cmd/wikt-import/          one-shot: raw kaikki dump -> compact JSONL or SQLite
packaging/arch/           PKGBUILD: Arch package (binary + offline dictionary)

internal/
  lexicon/                model: Word, PartOfSpeech, Gender, grammar value objects
    wiktionary/           adapter: live German Wiktionary  -> lexicon.Word
    wiktextract/          adapter: offline kaikki dump      -> lexicon.Word
  flashcard/              model: Note, Field, Deck + completeness invariant
    anki/                 adapter: card storage via pkg/ankiconnect
    ankidroid/            adapter: card storage in AnkiDroid via a Kotlin bridge
  deckbuilder/            core model: Suggestion
    usecase/              use cases: AddWord, ScanDeck, Apply, Decks + ports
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
