# План имплементации

Конкретные изменения по файлам для функциональности из
[functional-spec.md](./functional-spec.md).

## Принцип

DDD-разделение на ограниченные поддомены. **Корень пакета поддомена — только
модель** (value objects, сущности, инварианты). Всё остальное — адаптеры, слой
юзкейсов, порты — в подпакетах. Общего пакета `domain`/`models` нет.

Порты (интерфейсы) объявляет потребитель — слой юзкейсов `deckbuilder/usecase` (гошная
идиома «accept interfaces»); адаптеры удовлетворяют их структурно, не импортируя
ядро. Перевод между поддоменами (`lexicon.Word` → `flashcard.Note`) — явная
трансляция в `deckbuilder/usecase`. TUI вызывает сценарии ядра только внутри `tea.Cmd` и
зависит только от `deckbuilder/usecase`.

## Структура проекта

Стандартный гошный layout + DDD-поддомены; в корне поддомена — модель, остальное — в
подпакетах:

```
cmd/anki/                 # composition root: флаги, сборка зависимостей, запуск
cmd/wikt-import/          # разовый импорт: сырой дамп kaikki -> компактный JSONL или SQLite
packaging/arch/           # PKGBUILD: пакет для Arch (бинарь + офлайн-словарь)
internal/
  lexicon/                # ПОДДОМЕН — корень: только МОДЕЛЬ
    word.go               #   Word, PartOfSpeech, Gender, грам. value objects
    wiktionary/           #   подпакет-адаптер: live German Wiktionary API -> lexicon.Word
    wiktextract/          #   подпакет-адаптер: офлайн-дамп kaikki (dewiktionary) -> lexicon.Word
  flashcard/              # ПОДДОМЕН — корень: только МОДЕЛЬ
    note.go               #   Note, Field, Deck, DeckName + инвариант полноты
    anki/                 #   подпакет-адаптер: хранение карточек через pkg/ankiconnect
    ankidroid/            #   подпакет-адаптер: хранение карточек в AnkiDroid через Kotlin-мост
  deckbuilder/             # ЯДРО — корень: только МОДЕЛЬ
    suggestion.go         #   Suggestion
    usecase/              #   слой юзкейсов: AddWord, ScanDeck, Apply, Decks + порты
  tui/                    # слой интерфейса: Bubble Tea (зависит только от deckbuilder/usecase)
pkg/ankiconnect/          # переиспользуемый низкоуровневый HTTP-клиент AnkiConnect
mobile/                   # Android: composition root + фасад для gomobile bind (§7)
android/                  # Android-приложение: Kotlin/Compose, Gradle (§7)
```

`mobile/` лежит в корне, а не в `internal/`: gomobile генерирует обёртку в
отдельном модуле, и `internal`-пакеты ей недоступны.

Импорты — по пути модуля, например `anki/internal/lexicon`,
`anki/internal/deckbuilder/usecase`. Зависимости направлены внутрь: `deckbuilder/usecase`
зависит от портов, которые сам и объявляет; адаптеры зависят от модели своего
поддомена и инфраструктуры, но не от ядра.

## 1. Поддомен `lexicon` (`internal/lexicon`)

Модель — корень пакета (`word.go`):

- enum `PartOfSpeech`: `Noun`, `Verb`, `Adjective`, `Other`.
- `Word`: общая часть (`Lemma`, `PartOfSpeech`, `Definitions []string` —
  немецкие значения, `Russian []string` — русские переводы из `{{Übersetzungen}}`)
  плюс грамматические value objects под часть речи:
  - Noun: `Gender` (`m`/`f`/`n` → der/die/das), `Plural string`
  - Verb: `PartizipII string`, `Auxiliary string` (haben/sein), `Präteritum string`,
    `Reflexive bool`
  - Adjective: `Comparative string`, `Superlative string`

Адаптер — подпакет (`wiktionary/`), возвращает `lexicon.Word`:

- GET `https://de.wiktionary.org/w/api.php?action=query&prop=revisions&rvslots=main&rvprop=content&format=json&titles=<word>`
- Извлечение wikitext из ответа MediaWiki, парсинг шаблонов:
  - `{{Wortart|…|Deutsch}}` → часть речи
  - `{{Deutsch Substantiv Übersicht …}}` → `Genus`, `Nominativ Plural`
  - шаблон спряжения глагола → Partizip II, Hilfsverb, reflexive (`sich`)
  - секция `{{Übersetzungen}}`, строка `*{{ru}}:` → `Russian` (значения из
    `{{Ü|ru|…}}`/`{{Üt|ru|…}}`, ударение U+0301 снимается, дубликаты убираются)
- Запросы шлют заголовок `User-Agent` с именем клиента и адресом репозитория
  (политика Wikimedia: без заголовка — 403, с обезличенным — жёсткий лимит и частые
  429).
- Парсер `key=value` поверх содержимого шаблона.
- Обработка: страница отсутствует → ошибка «не найдено»; часть речи не распознана
  → `PartOfSpeech = Other` с определениями.

**Офлайн-адаптер — подпакет (`wiktextract/`)**, тоже реализует `Dictionary`:

- Источник — дамп kaikki.org `dewiktionary` (редакция Deutsch), одна JSON-запись
  на строку. `ParseEntry(line) (*lexicon.Word, ok)` маппит запись:
  - `lang_code != "de"` или `tags` содержит `"form-of"` → запись пропускается
    (это словоформы вроде «Genitiv Singular …», а не леммы).
  - род — из `tags` верхнего уровня (`masculine`/`feminine`/`neuter`);
  - формы из `forms[]` по тегам: Plural = `nominative`+`plural`; Partizip II =
    `participle`+`perfect`; Hilfsverb = `auxiliary`; Präteritum = теги ровно
    `["past"]`; Komparativ/Superlativ = `["comparative"]`/`["superlative"]`
    (берём первую одно-словную форму, для суперлатива допускаем префикс `am `);
  - определения — глоссы `senses[].glosses` (без form-of-значений), русский —
    `translations[]` с `lang_code:"ru"`. И то и другое ограничено (3 значения,
    6 переводов), чтобы карточка не разрасталась.
- Компактный дамп бывает двух форматов, `Open(path)` различает их по заголовку файла
  (`SQLite format 3\0`):
  - **JSONL** — json от `lexicon.Word`, по одной лемме на строку; грузится в память
    целиком (`map[lemma]Word`). Формат по умолчанию для десктопа.
  - **SQLite** — таблица `words(id, lemma UNIQUE, folded, data)` + индекс
    `(folded, id)`, `PRAGMA user_version = 1`; `data` — тот же json, `folded` —
    `strings.ToLower(lemma)`, посчитанный в Go (`lower()` в SQLite сворачивает только
    ASCII и потеряет Ä/Ö/Ü). Файл читается через fs.FS-VFS драйвера
    (`modernc.org/sqlite/vfs` поверх `os.DirFS`), а не через штатный Unix-слой SQLite:
    тот делает сырые системные вызовы Linux (`lstat` и др.), которые seccomp-фильтр
    Android запрещает, и процесс убивается `SIGSYS` при открытии словаря (наблюдалось
    на x86_64). Через VFS весь доступ к файлу идёт через пакет `os`. Заодно это строго
    read-only: ни блокировок, ни журналов рядом. Запросы идут по требованию, в память
    ничего не грузится — это
    формат для Android (§7), где in-memory вариант стоит ~74 МБ кучи. Файл с другим
    `user_version` отклоняется с понятной ошибкой. Драйвер — `modernc.org/sqlite`
    (чистый Go: без cgo на десктопе/Windows, кросс-компилируется под Android).
- `OpenSQLite(path)` — то же, но отказывает всему, кроме SQLite (для телефона, где
  in-memory JSONL неприемлем).
- `Lookup` в обоих форматах: точное совпадение, затем фолбэк по lower-case (леммы на
  карточках бывают не в том регистре); при нескольких кандидатах выигрывает первая
  запись дампа. Возвращает `lexicon.ErrNotFound`, когда слова нет. `Close()`
  закрывает SQLite (для JSONL — no-op).
- `cmd/wikt-import -in raw.jsonl -out <файл>` — разово стримит сырой дамп
  (поддержка `.gz`/`.bz2`), прогоняет `ParseEntry` и пишет компактный дамп (по одной
  лемме). Формат — по суффиксу `-out`: `.sqlite`/`.db` → SQLite
  (`wiktextract.CreateSQLite` → `Add` → `Close`, одна транзакция), иначе JSONL. Флаг
  `-compact` — вход уже компактный JSONL, а не сырой дамп: конвертация
  `de-compact.jsonl` → `de-compact.sqlite` без скачивания 3 ГБ. При ошибке
  недописанный выходной файл удаляется.

Выбор источника — флаг `cmd/anki -dict <дамп>` (JSONL или SQLite); по умолчанию указывает
на `data/de-compact.jsonl`, при отсутствии файла — фолбэк на live API.

(Порт `Dictionary`, который реализует адаптер, объявлен в `deckbuilder/usecase` — см. §4.)

## 2. Поддомен `flashcard` (`internal/flashcard`)

Модель — корень пакета (`note.go`):

- `DeckName string`, `Deck`, `Field`.
- `Note`: `Front`, `Back`, `Tags []string`, привязка к deck/model.
- Инвариант полноты: `IsComplete(note) bool` (пустой Back или нет ожидаемых
  грам. полей → неполная). Живёт в корне, т. к. это инвариант модели карточки.

Адаптер — подпакет (`anki/`), реализует порт `Cards` (объявлен в `deckbuilder/usecase`,
§4) через `pkg/ankiconnect`, транслируя модель в DTO:

- `Add` → `addNote`; `Decks` → `deckNames`
- `FindIncomplete` → `findNotes` (`deck:"<name>"`) + `notesInfo`, фильтр по
  `IsComplete`
- `Update` → `updateNoteFields` (только переданные поля)

Второй адаптер — подпакет `ankidroid/`, тот же порт `Cards` поверх AnkiDroid на
телефоне (§7). Сам объявляет нужный ему интерфейс `Store` (вызовы делает Kotlin
через ContentProvider AnkiDroid) только на gomobile-совместимых типах — `string`,
`int64`, `error`, коллекции JSON-строкой — поэтому `mobile.Bridge` с тем же набором
методов удовлетворяет ему структурно:

- `Add` → `AddNote(deck, front, back, tags)` (теги через пробел, как в Anki);
- `Decks` → `DeckNames()` (JSON-массив строк);
- `FindIncomplete` → `FindNotes(deck)` (JSON `[{id, front, back, tags}]`) +
  фильтр по `IsComplete`;
- `Update` → `UpdateField(id, field, value)` на каждое поле, в порядке имён.

Вызовы моста синхронные и не прерываются, поэтому `ctx` проверяется между ними.

## 3. Низкоуровневый клиент (`pkg/ankiconnect`)

Без доменных типов приложения — только конверт и действия:

- **Починить `getRequest`** (сейчас тело ответа игнорируется → блокирует build):
  AnkiConnect всегда отвечает HTTP 200 с `{"result": …, "error": …}`. Декодировать в
  обёртку, вернуть ошибку при `error != null`, размаршалить `result` в переданную
  цель.
- Методы-действия: `AddNote`, `DeckNames`, `FindNotes`, `NotesInfo`,
  `UpdateNoteFields` (опц. `CreateDeck`). Каждый объявляет свой params-тип и
  делегирует общему `getRequest`.
- Заголовки запроса: `Content-Type: application/json` и
  `Origin: http://localhost` — без `Origin` из списка `webCorsOriginList`
  AnkiConnect отвечает HTTP 403. Проверять `resp.StatusCode` и отдавать понятную
  ошибку со статусом и телом.

## 4. Ядро `deckbuilder` (`internal/deckbuilder`)

Модель — корень пакета (`suggestion.go`):

- `Suggestion{ NoteID uint64, Lemma string, Fields map[string]string, Skipped bool, Reason string }`.

Слой юзкейсов — подпакет (`deckbuilder/usecase`):

Outbound-порты (объявлены здесь, у потребителя; реализуются адаптерами структурно):

- `Dictionary { Lookup(ctx, lemma string) (*lexicon.Word, error) }`
- `Cards` интерфейс:
  - `Add(ctx, deck flashcard.DeckName, note flashcard.Note) (id uint64, err error)`
  - `Decks(ctx) ([]flashcard.DeckName, error)`
  - `FindIncomplete(ctx, deck flashcard.DeckName) ([]flashcard.Note, error)`
  - `Update(ctx, id uint64, fields map[string]string) error`

Inbound-порт (от него зависит TUI, чтобы не тянуть конкретный `service`):

- `Service` интерфейс; реализует приватный `service` (`var _ Service = (*service)(nil)`):
  - `PreviewWord(ctx, lemma) (flashcard.Note, error)` — lookup + трансляция, **без
    записи в Anki**: TUI показывает карточку и просит подтверждение.
  - `AddNote(ctx, deck, note) (uint64, error)` — запись уже подтверждённой карточки.
  - `AddWord(ctx, deck, lemma) (uint64, error)` — `PreviewWord` + `AddNote` одним
    шагом (для неинтерактивных вызовов).
  - `ScanDeck`, `Apply`, `Decks`.

Трансляция `lexicon.Word → flashcard.Note` (anti-corruption между поддоменами):

- Back строится единообразно: **русский перевод** (`strings.Join(Russian, ", ")`)
  → формы слова → немецкое значение под разделителем `──` (если определения есть
  и выше уже что-то есть). Разделы с пустыми данными пропускаются.
- Noun → Front `<артикль> <Lemma>`; формы: `Plural: die <Plural>` (плейсхолдер
  `—`/`-` отбрасывается через `normalizePlural`).
- Verb → Front `<Lemma>` (+ `sich`); формы: `Partizip II: <…> · Hilfsverb: <…>`,
  `Präteritum: <…>`.
- Adjective → формы: степени сравнения.
- Other → только перевод + определения.
- Теги `["german", "auto"]`.

`extractLemma(front) → lemma` нормализует шумный Front реальной колоды перед
поиском: убирает HTML (`<br>`, `&nbsp;`), берёт только первую альтернативу из
перечисления через `,`/`;`/`/`, отбрасывает ведущие артикли (`der/die/das/ein/
eine`) и `sich` (в любой позиции — `sich freuen`, `entspannen sich`), затем
хвостовые грамматические маркеры — одиночные буквы и короткие окончания
множественного/женского рода (`n`, `e`, `en`, `er`, `in`, `nen`), голые символы
(`=`, `¨`, `ö`), скобочные пометки (`(ab)`, `(-e)`), маркеры через дефис как
отдельным токеном (`-en`, `-er`), так и приклеенные к лемме (`Kaugummi-s`).
Многословные выражения сохраняются целиком (срезаются только хвостовые маркеры).

Сценарии (`service.go`):

- `PreviewWord(ctx, lemma)` → извлечь lemma (`extractLemma`, как в ScanDeck,
  т.к. страницы Wiktionary озаглавлены по голой лемме) → `Dictionary.Lookup` →
  трансляция (артикль восстанавливается по роду) → вернуть `flashcard.Note`
  **без записи**.
- `AddNote(ctx, deck, note)` → `Cards.Add`.
- `AddWord(ctx, deck, lemma)` → `PreviewWord` + `AddNote` одним шагом.
- `ScanDeck(ctx, deck) ([]Suggestion, error)`:
  1. `Cards.FindIncomplete(deck)`.
  2. Из Front извлечь lemma (`extractLemma`), `Dictionary.Lookup`.
  3. Собрать недостающие поля через ту же трансляцию →
     `Suggestion{ NoteID, Lemma, Fields }`.
  4. Не найдено / неоднозначно → `Suggestion{ Skipped: true, Reason }`.
- `Apply(ctx, sel []Suggestion) (updated, skipped int, err error)` →
  `Cards.Update` по выбранным.
- `Decks(ctx)` → проброс `Cards.Decks` (чтобы TUI не зависел от порта напрямую).

Тест-даблы — подпакет (`deckbuilder/usecase/usecasetest`): программируемые фейки
`Dictionary`, `Cards` и `Service`, переиспользуемые тестами ядра (D) и TUI (E),
чтобы моки не расходились. Трансляция, извлечение lemma и сценарии — под
table-тестами на этих фейках.

## 5. TUI на Bubble Tea (`internal/tui`)

Зависимости в `go.mod` (сейчас их нет; Go 1.25 совместим):

- `github.com/charmbracelet/bubbletea`
- `github.com/charmbracelet/bubbles` (`textinput`, `list`, `spinner`)
- `github.com/charmbracelet/lipgloss`
- `github.com/lrstanley/bubblezone` — зоны касаний (координаты отрисованных кнопок и строк)

Файлы пакета `internal/tui`:

- `model.go` — `tea.Model`: enum `state`, компоненты, `Init/Update/View`.
- `commands.go` — `tea.Cmd`-обёртки над сценариями `deckbuilder/usecase`: `AddWord`,
  `ScanDeck`, `Apply`, `Decks`. TUI знает только про `deckbuilder/usecase`, не про порты
  и адаптеры.
- `styles.go` — цветные стили lipgloss, собранные в одном месте (`View` берёт стили
  отсюда, цвета не хардкодятся по месту):
  - семантические стили статусов: `ok` (зелёный), `err` (красный),
    `warn`/`skipped` (жёлтый);
  - цвет рода для существительных: der/die/das — три разных
    `lipgloss.AdaptiveColor`;
  - акценты: заголовок, выбранный пункт `list`, активный `textinput`, рамка
    кнопок и клавиши в них (`Button`, `ButtonKey`).
  - Цвета — `lipgloss.AdaptiveColor` (тёмная/светлая тема). lipgloss сам уважает
    `NO_COLOR` и не-TTY → монохромная деградация без доп. кода.
- `actions.go` — тип `action` (`actSelect`, `actBack`, `actQuit`, `actLookup`,
  `actManual`, `actClear`, `actAdd`, `actEdit`, `actSave`, `actFocusFront`,
  `actFocusBack`, `actNextWord`, `actToggle`, `actApply`, `actMenu`, `actPrevPage`,
  `actNextPage`) и `Model.do`: вся логика переходов. Клавиши и касания только
  переводят событие в действие, поэтому клавиша и кнопка не расходятся. Кнопки `Back` и
  `Cancel` обе вызывают `actBack`. `do` игнорирует `actAdd` вне предпросмотра и
  `actApply` вне списка дополнений: только они пишут в Anki.
- `keys.go` — `keyAction` (клавиша → действие для текущего экрана) и `forwardKey`
  (остальное — в активный компонент).
- `buttons.go` — `button`, `Model.buttons()` (кнопки текущего экрана — единственный
  источник и для отрисовки, и для проверки попадания), `renderButtons` (рамка, перенос
  по ширине, каждая кнопка — зона `btn-<id>`), `deckFooterButtons` /
  `modeFooterButtons` (самые высокие футеры выбора deck и режима), `resizeLists`.
- `mouse.go` — `handleMouse` и `hitTest(msg) (target, bool)`; `target{zone, act,
  before}`, где `before` — необязательный предшаг (например, выбрать тапнутую строку).
  Тап — нажатие левой кнопки и отпускание (левой или `none` для X10) в одной зоне;
  если зоны нажатия и отпускания различаются, ничего не происходит. Отпускание без
  нажатия засчитывается. Проверяются кнопки текущего экрана, затем только видимые
  строки списков (`deck-row-<i>`, `mode-row-<i>` — текущая страница; `scan-row-<i>` —
  окно) и поля редактора (`field-front`, `field-back`); колесо двигает курсор.
- `lists.go` — `zoneDelegate` (обёртка над `list.DefaultDelegate`: строка дополняется
  до ширины списка и помечается зоной, поэтому тапается вся строка), `pageButtons`,
  листание (`page`) и прокрутка (`scroll`).
- `scanlist.go` — окно строк списка дополнений (`scanWindow`, `scanOffset`,
  `scanFooterButtons`, `clampScanOffset`). Строка выводится в одну строку экрана
  (переводы строк и табуляции — пробелы) и обрезается по ширине окна.

Модель держит собственный `*zone.Manager`; `View` = `zones.Scan(clipToHeight(render(),
height))`. Bubble Tea отбрасывает верхние строки вида, не влезающего в окно, поэтому
зоны считаются по уже обрезанному виду, иначе на низком окне (например, при открытой
экранной клавиатуре) тапы промахиваются. Каждая прокручиваемая область рассчитывается по
своему самому высокому возможному футеру: deck — Prev, Next, Quit; режим — Prev, Next,
Back, Quit; дополнения — Prev, Next, Apply с самым широким счётчиком, Back. Поэтому
высота не зависит от кнопок, которые сама определяет, а окно дополнений не меняется
при отметке строк. Листание дополнений сдвигает окно и курсор на высоту окна; при
росте окна смещение подтягивается назад, чтобы сверху не оставалось скрытых строк.
`cmd/anki` запускает программу с `tea.WithMouseCellMotion()`.
Фильтрация списка deck (`/`) отключена (`SetFilteringEnabled(false)`).

Состояния и переходы (`state`):

1. `stateDeckPick` — список из `DeckNames`; выбор → `stateModePick`.
   Пропускается, если deck задан флагом.
2. `stateModePick` — выбор режима: добавление слова → `stateAddInput`;
   сканирование → `stateScanLoading`.

Режим добавления слова (предпросмотр обязателен — карточка не пишется в Anki, пока
пользователь не подтвердил):

3. `stateAddInput` — `textinput`; Enter → preview-cmd (`PreviewWord`) →
   `stateAddLoading`.
4. `stateAddLoading` — `spinner` («Looking up»); по `previewDoneMsg{Note}` →
   `stateAddPreview`, по `lookupErrMsg` → `stateAddResult` с ошибкой.
5. `stateAddPreview` — рендер будущей карточки (Front/Back/tags); `Enter`/`y` →
   подтвердить → add-cmd (`AddNote`) → `stateAddSaving`; `Esc`/`n` → отмена →
   `stateAddInput` (кнопки `Add`/`Edit`/`Cancel`).
6. `stateAddSaving` — `spinner` («Adding»); по `addDoneMsg`/`addErrMsg` →
   `stateAddResult`.
7. `stateAddResult` — итог (id заметки или ошибка); любая клавиша → `stateAddInput`.

Режим сканирования:

8. `stateScanLoading` — `spinner`; на входе запускает scan-cmd
   (`deckbuilder.ScanDeck`); по `scanDoneMsg` → `stateScanList`.
9. `stateScanList` — список с чекбоксами и окном прокрутки (предложенные дополнения);
   тап по строке или `space` — отметить/снять, `a` — применить выбранные (apply-cmd) →
   `stateApplyLoading`, `Esc` → `stateModePick`.
10. `stateApplyLoading` — `spinner`; по `applyDoneMsg` → `stateScanSummary`.
11. `stateScanSummary` — итог (обновлено/пропущено) → `stateModePick`.

Сообщения: `decksMsg`, `previewDoneMsg{flashcard.Note}`, `lookupErrMsg{error}`,
`addDoneMsg{uint64}`, `addErrMsg{error}`, `scanDoneMsg{[]Suggestion}`,
`scanErrMsg{error}`, `applyDoneMsg{updated, skipped int}`, `applyErrMsg{error}`.

Редактор: заголовок и поле каждого из Front/Back — отдельные зоны (`field-front-label`, `field-front`, `field-back-label`, `field-back`), чтобы видимое поле тапалось даже при обрезанном заголовке. Высота textarea Back в `setSize` — `clamp(h - editorChrome - footer, 2, 6)`, при неизвестной высоте 6.

**Правило:** все HTTP-вызовы — только внутри `tea.Cmd`, возвращающих `tea.Msg`.
В `Update` никаких синхронных сетевых вызовов, иначе UI зависает.

## 6. Точка входа (`cmd/anki/main.go`)

Composition root — единственное место, где сходятся адаптеры:

- Флаги (с дефолтами под сетап пользователя, чтобы TUI запускался без флагов):
  `-anki` (`http://localhost:8765`), `-deck` (`DEUTSCH`), `-model` (`Простая`),
  `-dict` (`data/de-compact.jsonl`). Если файла дампа нет — мягкий фолбэк на live
  Wiktionary API (не ошибка), с сообщением в stderr.
  `defaultDictPath` — `var`, а не `const`: пакетная сборка вшивает установленный
  путь через `-ldflags "-X main.defaultDictPath=..."`.
- Создать `slog.Logger`, `ankiconnect` клиент → `flashcard/anki` адаптер (`Cards`),
  `lexicon/wiktionary` адаптер (`Dictionary`), затем `deckbuilder/usecase` сервис с этими
  портами.
- Собрать `tui` model с инъекцией сервиса `deckbuilder/usecase`.
- `tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()`.

### Пакет для Arch Linux (`packaging/arch/PKGBUILD`)

Таргет `task package:arch` запускает `makepkg -i` (сборка + установка через
`pacman -U`, спросит sudo) над локальным PKGBUILD, который
собирает пакет прямо из текущего чекаута (`source=()`, репо = `$startdir/../..`):

- бинарь `cmd/anki` → `/usr/bin/anki-deutsch` (имя `anki` занято самим Anki);
- `data/de-compact.jsonl` → `/usr/share/anki-deutsch/de-compact.jsonl`, путь вшит в
  `defaultDictPath` через `-X`; без дампа таргет и `prepare()` падают с подсказкой;
- `pkgver` = `r<число коммитов>.<short sha>`; `check()` гоняет `go test ./...`.

`BUILDDIR` указывает на `packaging/arch/_build`: каталоги с `_` Go пропускает в
`./...`, иначе `go build/test ./...` спотыкается о `src/`/`pkg/` makepkg.

## 7. Android (`mobile/` + Kotlin-приложение)

Ядро (`lexicon`, `flashcard`, `deckbuilder/usecase`) переиспользуется на Android
через `gomobile bind`; UI пишется заново на Jetpack Compose, хранилище — AnkiDroid
вместо AnkiConnect.

### Go-фасад `mobile/` (сделан)

Android-аналог `cmd/anki` + `internal/tui`: composition root и единственный пакет,
который видит Kotlin. Экспортируемый API ограничен типами gomobile (знаковые
целые, `float`, `bool`, `string`, `[]byte`, указатели на экспортируемые структуры,
интерфейсы, не больше `(value, error)` в результате), поэтому:

- `Bridge` — интерфейс, который реализует Kotlin (см. `ankidroid.Store`);
  `var _ ankidroid.Store = Bridge(nil)` держит их в синхроне.
- `NewApp(bridge, dictPath) (*App, error)` — офлайн-дамп (только SQLite,
  `wiktextract.OpenSQLite`), если файл есть и открывается, иначе live
  Wiktionary с таймаутом HTTP 20 с (мобильная сеть виснет чаще). Имя `NewApp`, а не
  `New`: иначе в Kotlin получится `Mobile.new_`.
- `App.Decks() *StringList`, `App.Preview(lemma) *Note`, `App.Add(deck, *Note) int64`,
  `App.Scan(deck) *Scan`, `App.Apply(*Scan) *ApplyResult`, `App.Offline() bool`,
  `App.Close() error`.
- `Close` освобождает файл офлайн-словаря. Kotlin обязан вызвать его у каждого `App`,
  который заменяет или бросает (пересборка после загрузки словаря, Retry, уничтожение
  ViewModel): финализаторов на стороне Go нет, иначе каждый брошенный `App` держит
  открытый SQLite-хэндл до конца процесса. Повторный `Close` безвреден.
- Файл словаря, который есть, но не открывается (битая загрузка, другая версия схемы,
  JSONL), — **не ошибка**: предупреждение в лог и фолбэк на live Wiktionary
  (`Offline() == false`). Иначе приложение не смогло бы стартовать и добраться до
  экрана, с которого скачивается исправный словарь.
- Коллекции — обёртки `Len()`/`Get(i)` (`StringList`, `Scan`); ID — `int64`; теги —
  строка через пробел.
- «Слово не найдено» — `Preview` возвращает `nil` без ошибки: сентинел-ошибки
  (`lexicon.ErrNotFound`) через gomobile не проходят.
- `Scan.Get(i)` отдаёт общий `*Suggestion`: UI переключает `Selected` на месте и
  передаёт `Scan` обратно в `Apply`. Заполнимые предложения выбраны сразу, как в TUI.
  Карта полей (`map[string]string`) не биндится и хранится в неэкспортируемом поле.
- Все вызовы блокирующие — Kotlin вызывает их на `Dispatchers.IO`. `context` наружу
  не выставлен; отмена долгого `Scan` — открытый вопрос.
- `slog` пишет в stderr, gomobile перенаправляет его в logcat.

Сборка: `gomobile`/`gobind` закреплены в `go.mod` блоком `tool`.
`task mobile:check` гоняет `gobind` (SDK не нужен) и падает, если какой-то метод
пропущен из-за неподдерживаемых типов — запускать после любых правок API.
`task mobile:aar` собирает `bin/ankideutsch.aar` (нужны Android SDK + NDK,
`ANDROID_HOME`); Java-пакет `ankideutsch.mobile`.

### Kotlin-приложение (`android/`)

Один Gradle-модуль `android/app` (Kotlin + Jetpack Compose, Material 3), пакет
`io.github.uroborosq.ankideutsch`. `.aar` из `task mobile:aar` копируется в
`android/app/libs` (`task android:aar`, в git не хранится).

```
android/app/src/main/kotlin/io/github/uroborosq/ankideutsch/
  anki/Fields.kt               чистые хелперы: FLDS split/join, поисковый запрос, JSON моста
  anki/AnkiStore.kt            интерфейс доступа к AnkiDroid + NoteRow
  anki/AnkiDroidBridge.kt      логика моста (тот же набор методов, что у Go-`Bridge`)
  anki/ContentProviderStore.kt AnkiStore на AddContentApi + ContentResolver
  core/Core.kt                 Core / ScanSession / Card / ScanItem — юзкейсы для UI
  core/GoCore.kt               Core поверх ankideutsch.mobile.App
  dict/DictionaryDownloader.kt загрузка офлайн-словаря (gunzip в файл, атомарно)
  ui/Screen.kt, MainViewModel.kt   машина состояний (аналог модели TUI)
  ui/Screens.kt                composable-экраны
  MainActivity.kt              composition root: проверка доступа к AnkiDroid, связка
```

Два шва ради тестируемости на JVM (без устройства и без нативной библиотеки):

- **`AnkiStore`** — всё, что требует ContentProvider. Реализация
  `ContentProviderStore` намеренно без логики; решения (какой deck, какой тип
  заметки, позиции полей, дубликаты) принимает `AnkiDroidBridge` и тестируется на
  фейковом `AnkiStore`.
- **`Core`** — Go-ядро за интерфейсом; `MainViewModel` тестируется на фейковом
  `Core`, `GoCore` — тонкий маппинг поле-в-поле.

Владение ресурсами:

- `MainViewModel` владеет каждым построенным `Core` и закрывает его (`Core.close()` →
  `App.Close()`) ровно один раз — при замене, при неудачной загрузке deck'ов и в
  `onCleared`.
- Лямбды, которые Activity передаёт в `MainViewModel.start`, захватывают только
  `applicationContext`: ViewModel переживает Activity при повороте экрана.

Мост к AnkiDroid (`com.ichi2.anki.api.AddContentApi` + `FlashCardsContract`,
библиотека `com.github.ankidroid:Anki-Android:api-v1.1.0` с JitPack):

- Разрешение `com.ichi2.anki.permission.READ_WRITE_DATABASE` (runtime-запрос) и
  блок `<queries>` в манифесте (видимость пакета AnkiDroid на Android 11+).
- `DeckNames` — `getDeckList()`, имена отсортированы без учёта регистра.
- `AddNote` — deck ищется по точному имени. **Тип заметки**: `Basic`, если у него есть
  поля `Front` и `Back`; иначе собственный `Basic (anki-deutsch)`, который создаётся
  один раз через `addNewBasicModel` (в локализованном AnkiDroid штатный тип и его
  поля называются иначе). В `AddContentApi` нет `findModelIdByName` — тип ищется по
  имени в `getModelList()`. Позиции полей — по `getFieldList(modelId)`. Дубликаты
  запрещены: если `Front` — первое поле и `findDuplicateNotes` что-то нашёл, ошибка
  «… is already in AnkiDroid».
- `FindNotes` — query по `FlashCardsContract.Note.CONTENT_URI`, где `selection` —
  поисковая строка Anki `deck:"<name>"`; экранируются `"`, `\` и подстановочные `_`,
  `*` (они действуют и внутри кавычек — иначе «Deutsch_A1» захватил бы «Deutsch-A1»).
  Как и в самом Anki, поиск включает подколоды `<name>::…`. Пустой результат
  AnkiDroid отдаёт `null`-курсором — это пустой список, не ошибка. Поля из `FLDS`
  (разделитель `\u001f`). Заметки, у типа которых нет `Front`/`Back` (cloze,
  локализованный Basic), пропускаются — дополнить их всё равно нельзя.
- `UpdateField` — чтение заметки + замена одного поля + `updateNoteFields` (API
  AnkiDroid принимает только полный массив полей), остальные поля сохраняются.

UI — одна Activity, состояние в `MainViewModel` (`StateFlow<Screen>`), все вызовы
`Core` на `Dispatchers.IO`. Экраны повторяют TUI: выбор deck → меню режима →
добавление слова (ввод → превью → редактор) или сканирование (список с чекбоксами →
итог). Отличия от TUI: отдельного экрана «Результат» нет — «Added note N» или
ошибка показываются строкой на экране ввода; ошибка AnkiDroid/словаря при загрузке
deck'ов, сканировании или применении — экран с сообщением и `Retry`. Действие, не
подходящее текущему экрану (двойной тап), игнорируется; пока идёт запрос (поиск,
добавление, сканирование, применение), «назад» ничего не делает.

Доступ к AnkiDroid проверяется при каждом `onResume`: не установлен → экран с
кнопкой установки; нет разрешения → экран с запросом (после отказа — подсказка
открыть AnkiDroid/настройки); есть → запуск `MainViewModel.start`.

Офлайн-словарь — SQLite-дамп (см. `wiktextract`), в APK не входит. Он **скачивается
по кнопке** на экране меню (`de-compact.sqlite.gz`, ~18 МБ, из отдельного релиза с
фиксированным тегом `dictionary-v1` — номер в теге равен версии схемы словаря;
workflow релиза дополнительно кладёт копию в каждый релиз приложения, потому что
версия 0.1.0 качает словарь из «latest») в `filesDir`, распаковывается
на лету в `.part` и переименовывается только целиком; после установки `Core`
пересоздаётся. Если скачанный файл не открылся как словарь, статус — «could not be
opened», работа продолжается на live Wiktionary, загрузку можно повторить. Пока словаря нет — live Wiktionary. Нужно разрешение `INTERNET`.

Проверка на эмуляторе (Android 12 / API 31, x86_64, AnkiDroid 2.25.3): запрос
разрешения, список deck'ов, добавление слова (live Wiktionary), отказ на дубликате,
ручная карточка, сканирование пустой колоды, сканирование + применение с
офлайн-словарём SQLite, старт с битым файлом словаря, поворот экрана. AnkiDroid должен
быть установлен и один раз запущен до выдачи разрешения. Не проверено: физическое
устройство (arm64/arm), локализованный AnkiDroid (ветка с собственным типом заметки).
Там же на релизных сборках из GitHub: обновление 0.1.0 → 0.1.1 поверх без
переустановки, загрузка словаря кнопкой и поиск по нему в режиме полёта.

Сборка: системный Gradle (без wrapper) на JDK 21, AGP со встроенным Kotlin, SDK из
пакетов дистрибутива (`ANDROID_HOME=/opt/android-sdk`). `compileSdk` и
`buildToolsVersion` закреплены под установленные пакеты, чтобы Gradle не пытался
докачивать компоненты в root-каталог; версия Compose BOM ограничена доступным
`compileSdk`. Задачи: `task android:aar`, `task android:test`, `task android:apk`
(JDK задаётся переменной `ANDROID_JAVA_HOME`).

Релиз: тип сборки `release` — R8-минификация (`proguard-rules.pro` сохраняет `go.**`
и `ankideutsch.**`: нативная библиотека ищет классы по именам через JNI), APK на
каждый ABI + universal (сплиты включаются только для release-задач, чтобы у
debug-сборки осталось одно имя файла). Подпись — из `android/keystore.properties`
(вне git); без файла сборка даёт неподписанные APK. `versionName`/`versionCode`
передаются свойствами Gradle. `.github/workflows/release.yml` по тегу `vX.Y.Z`
ставит компоненты SDK/NDK, гоняет тесты, собирает ядро и приложение, подписывает
ключом из секретов репозитория (`KEYSTORE_BASE64`, `KEYSTORE_PASSWORD`) и публикует
GitHub-релиз; `versionCode = major·10⁶ + minor·10³ + patch`. Один ключ + растущий
`versionCode` — условие установки обновления поверх старой версии.

## 8. Тесты

Unit-тесты лежат рядом с кодом в каждом пакете (`testdata/` для фикстур):

- `internal/lexicon/wiktextract` — SQLite-дамп: точный/регистронезависимый поиск
  (в т. ч. не-ASCII), «первая запись выигрывает», версия схемы, отмена `ctx`;
  `cmd/wikt-import` — выбор формата по суффиксу и `-compact`.
- `internal/lexicon/wiktextract` — `ParseEntry` на реальных JSON-фикстурах kaikki
  (существительное с/без Plural, глагол, прилагательное), `Client.Open`+`Lookup`
  на компактном дампе.
- `internal/lexicon/wiktionary` — table-тесты парсера на фикстурах wikitext
  (существительное / глагол / прилагательное / не найдено).
- `internal/flashcard` — инвариант `IsComplete` по частям речи.
- `internal/flashcard/anki` — `httptest.Server` вместо AnkiConnect: проверка
  трансляции и формы конверта.
- `internal/flashcard/ankidroid` — фейковый `Store`: трансляция, разбор JSON, теги,
  невалидные ID, порядок полей в `Update`, проброс ошибок и отмена `ctx`.
- `android/` (JVM, `task android:test`) — `FieldsTest` (форматы AnkiDroid и JSON
  моста), `AnkiDroidBridgeTest` (фейковый `AnkiStore`: выбор типа заметки, дубликаты,
  пропуск чужих типов, сохранение остальных полей), `DictionaryDownloaderTest`
  (атомарность, не-gzip, обрыв), `MainViewModelTest` (переходы на фейковом `Core`).
  `ContentProviderStore`, `GoCore` и composable-экраны проверяются только на устройстве.
- `mobile` — in-memory `Bridge` + фейковый словарь: `Preview` (в т. ч. `nil` при
  «не найдено»), `Add`, `Scan`/`Apply` с выбором и ошибками, выбор словаря в `NewApp`
  (временный дамп / отсутствующий файл). Биндибельность API — `task mobile:check`.
- `pkg/ankiconnect` — `httptest.Server`: конверт и проброс ошибок из тела.
- `internal/deckbuilder/usecase` — трансляция `Word → Note`, `ScanDeck`/`Apply`,
  извлечение lemma (на фейках `usecasetest`).
- `internal/tui` — `Update(msg) -> model` чистый: подаём сообщения, проверяем
  переходы (на фейке `Service`); терминал не нужен.

Contract-тесты — compile-time-проверки структурного соответствия адаптеров портам:
`var _ usecase.Dictionary = (*wiktionary.Client)(nil)`,
`var _ usecase.Cards = (*anki.Adapter)(nil)`, `var _ usecase.Cards = (*ankidroid.Adapter)(nil)`,
`var _ ankidroid.Store = Bridge(nil)`, `var _ usecase.Service = (*service)(nil)`.

Интеграционные тесты (тег `//go:build integration`) — реальные пакеты, внешний HTTP
на `httptest`: `usecase` + `flashcard/anki` (AnkiConnect-двойник) и `usecase` +
`lexicon/wiktionary` (ответ MediaWiki) сквозь трансляцию, без моков портов.

Прогон: `go test ./... -race`, `go test -tags integration ./...`, `go vet ./...`.
Подробное разбиение тестов по агентам — в [subagent-plan.md](./subagent-plan.md).

## Порядок реализации

1. Создать каркас layout (`cmd` / `internal` / `pkg`); перенести существующий код в
   `pkg/ankiconnect`.
2. Починить `getRequest` (разблокирует `go build`).
3. Поддомен `lexicon`: модель (корень) + адаптер `wiktionary` с тестами.
4. Дополнить `pkg/ankiconnect` действиями (`AddNote`, `DeckNames`, `FindNotes`,
   `NotesInfo`, `UpdateNoteFields`).
5. Поддомен `flashcard`: модель (корень) + адаптер `anki` с тестами.
6. Ядро `deckbuilder`: модель `Suggestion` (корень) + `usecase` (порты, трансляция,
   сценарии `AddWord`/`ScanDeck`/`Apply`/`Decks`) + тесты.
7. TUI (Bubble Tea) — оба режима (`internal/tui`).
8. Связка в `cmd/anki/main.go`.
9. Android: адаптер `flashcard/ankidroid` + фасад `mobile/`, SQLite-словарь,
   Kotlin-приложение в `android/` (§7) — сделано; проверено на эмуляторе
   (Android 12, x86_64, AnkiDroid 2.25.3), на физическом устройстве (arm64) — нет.

## Открытые вопросы

- Источник данных: Wiktionary (без ключа, парсинг wikitext) или платный API (ключ).
- Выбор deck: экран-список через `DeckNames` или только флаг `-deck`.
- Android: отмена долгого `Scan` из UI (сейчас `context` через gomobile не выставлен).
