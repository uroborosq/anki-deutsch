# Touch-screen TUI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Сделать TUI полностью управляемым касаниями (кнопки в рамке, тап по строкам списков и полям редактора) для сенсорного экрана с простой экранной клавиатурой без `ctrl`/`esc`/`tab`/стрелок, сохранив все существующие клавиши.

**Architecture:** Вся логика переходов переносится в единый метод `m.do(action)`; клавиши (`keys.go`) и касания (`mouse.go`) только переводят своё событие в `action`. Кнопки текущего экрана описывает `m.buttons()` — один источник для отрисовки и для проверки попадания. Координаты зон считает `github.com/lrstanley/bubblezone` (собственный `*zone.Manager` в модели, `View` = `zones.Scan(render())`).

**Tech Stack:** Go 1.25, bubbletea v1.3.10, bubbles v1.0.0 (`list`, `textinput`, `textarea`), lipgloss v1.1.0, bubblezone v1.0.0.

**Спецификация:** `docs/superpowers/specs/2026-11-24-touch-screen-tui-design.md`.

---

## Важные факты перед началом

- **bubblezone обновляет зоны асинхронно.** `Manager.Scan` отправляет координаты в канал, их записывает одна фоновая горутина в порядке поступления (`manager.go:242` в модуле bubblezone). Поэтому тестовый хелпер `zoneCenter` (Task 3) дописывает в конец отрисовки зону-маркер и ждёт её появления: после этого все зоны этой и всех предыдущих отрисовок гарантированно применены. Перед отрисовкой он сливает очередь и очищает искомый id, поэтому устаревшие координаты с прошлого экрана не возвращаются.
- **Линтеры:** `golangci-lint` с `wsl_v5` (пустые строки вокруг блоков), `gofumpt`, `gci` (группы импортов: stdlib / сторонние / `anki/...`). `task fmt` исправляет большинство замечаний автоматически; после каждого `task fmt` повторно запускайте `task lint`.
- **Коммиты через Bash:** только повторяющиеся `-m`, без PowerShell here-string (см. CLAUDE.md). Каждый коммит заканчивается `-m "Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"`.
- Без TTY lipgloss не выводит цветовые ANSI-коды, поэтому в тестах `View()` содержит только текст (маркеры зон `Scan` удаляет).
- Существующий хелпер `update(t, m, msg) (*Model, tea.Cmd)` лежит в `internal/tui/model_test.go` — используйте его.

## Структура файлов

| Файл | Статус | Ответственность |
| --- | --- | --- |
| `internal/tui/actions.go` | создать | тип `action`, `do`, помощники переходов (`lookup`, `back`, `saveEdit`, …) |
| `internal/tui/keys.go` | создать | `handleKey`, `keyAction`, `editKeyAction`, `forwardKey` |
| `internal/tui/buttons.go` | создать | тип `button`, готовые кнопки, `buttons()`, `renderButtons()`, `resizeLists()` |
| `internal/tui/mouse.go` | создать | `handleMouse`, `tapContent`, зоны полей редактора |
| `internal/tui/lists.go` | создать | `zoneDelegate`, `tappedRow`, `scroll`, `page`, кнопки листания |
| `internal/tui/scanlist.go` | создать | окно строк списка дополнений: `scanWindow`, `moveScanCursor`, `clampScanOffset` |
| `internal/tui/model.go` | изменить | поле `zones`, `scanOffset`; `View`→`render`; удалить `handleKey`/`handleEditKey`/`handleScanKey`/`hints`; футеры экранов |
| `internal/tui/styles.go` | изменить | `+Button`, `+ButtonKey`, `-KeyHint` |
| `cmd/anki/main.go` | изменить | `tea.WithMouseCellMotion()` |
| `internal/tui/*_test.go` | создать | `actions_test.go`, `buttons_test.go`, `zones_test.go`, `mouse_test.go`, `lists_test.go`, `scanlist_test.go` |
| `docs/functional-spec.md`, `docs/implementation-plan.md`, `README.md`, спецификация | изменить | синхронизация документации |

---

### Task 1: Единая маршрутизация через действия

Чистый рефакторинг: поведение клавиатуры не меняется, существующие тесты `model_test.go` должны пройти без правок.

**Files:**
- Create: `internal/tui/actions.go`, `internal/tui/keys.go`, `internal/tui/actions_test.go`
- Modify: `internal/tui/model.go:256-373` (удалить `handleKey`), `:439-477` (удалить `handleEditKey`), `:492-517` (удалить `handleScanKey`)

- [ ] **Step 1: Написать падающие тесты**

Создать `internal/tui/actions_test.go`:

```go
package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"anki/internal/deckbuilder/usecase/usecasetest"
)

func runes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestKeyActionMapping(t *testing.T) {
	tests := []struct {
		name  string
		state state
		focus int
		key   tea.KeyMsg
		want  action
		ok    bool
	}{
		{"deck enter", stateDeckPick, 0, tea.KeyMsg{Type: tea.KeyEnter}, actSelect, true},
		{"mode enter", stateModePick, 0, tea.KeyMsg{Type: tea.KeyEnter}, actSelect, true},
		{"mode esc", stateModePick, 0, tea.KeyMsg{Type: tea.KeyEsc}, actBack, true},
		{"input enter", stateAddInput, 0, tea.KeyMsg{Type: tea.KeyEnter}, actLookup, true},
		{"input ctrl+e", stateAddInput, 0, tea.KeyMsg{Type: tea.KeyCtrlE}, actManual, true},
		{"input ctrl+u", stateAddInput, 0, tea.KeyMsg{Type: tea.KeyCtrlU}, actClear, true},
		{"input esc", stateAddInput, 0, tea.KeyMsg{Type: tea.KeyEsc}, actBack, true},
		{"input letter", stateAddInput, 0, runes("a"), actNone, false},
		{"preview enter", stateAddPreview, 0, tea.KeyMsg{Type: tea.KeyEnter}, actAdd, true},
		{"preview y", stateAddPreview, 0, runes("y"), actAdd, true},
		{"preview e", stateAddPreview, 0, runes("e"), actEdit, true},
		{"preview n", stateAddPreview, 0, runes("n"), actBack, true},
		{"edit esc", stateAddEdit, 0, tea.KeyMsg{Type: tea.KeyEsc}, actBack, true},
		{"edit ctrl+s", stateAddEdit, 0, tea.KeyMsg{Type: tea.KeyCtrlS}, actSave, true},
		{"edit tab from front", stateAddEdit, 0, tea.KeyMsg{Type: tea.KeyTab}, actFocusBack, true},
		{"edit tab from back", stateAddEdit, 1, tea.KeyMsg{Type: tea.KeyTab}, actFocusFront, true},
		{"edit letter", stateAddEdit, 0, runes("x"), actNone, false},
		{"result any", stateAddResult, 0, runes("x"), actNextWord, true},
		{"scan space", stateScanList, 0, tea.KeyMsg{Type: tea.KeySpace}, actToggle, true},
		{"scan a", stateScanList, 0, runes("a"), actApply, true},
		{"scan esc", stateScanList, 0, tea.KeyMsg{Type: tea.KeyEsc}, actBack, true},
		{"scan j", stateScanList, 0, runes("j"), actNone, false},
		{"summary any", stateScanSummary, 0, runes("x"), actMenu, true},
		{"loading", stateAddLoading, 0, tea.KeyMsg{Type: tea.KeyEnter}, actNone, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New(usecasetest.FakeService{}, "Deutsch")
			m.state = tt.state
			m.editFocus = tt.focus

			got, ok := m.keyAction(tt.key)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("keyAction = (%d, %v), want (%d, %v)", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestDoBack(t *testing.T) {
	tests := []struct {
		name        string
		defaultDeck string
		setup       func(m *Model)
		want        state
	}{
		{"mode pick to deck pick", "", func(m *Model) { m.state = stateModePick }, stateDeckPick},
		{"mode pick with flag deck stays", "Deutsch", func(*Model) {}, stateModePick},
		{"input to mode pick", "Deutsch", func(m *Model) { m.state = stateAddInput }, stateModePick},
		{"preview to input", "Deutsch", func(m *Model) { m.state = stateAddPreview }, stateAddInput},
		{"edit to preview", "Deutsch", func(m *Model) { m.state = stateAddEdit }, stateAddPreview},
		{"manual edit to input", "Deutsch", func(m *Model) {
			m.state = stateAddEdit
			m.manualEdit = true
		}, stateAddInput},
		{"scan list to mode pick", "Deutsch", func(m *Model) { m.state = stateScanList }, stateModePick},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New(usecasetest.FakeService{}, tt.defaultDeck)
			tt.setup(m)

			next, _ := m.do(actBack)
			if got := next.(*Model).state; got != tt.want {
				t.Fatalf("state = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestDoManualOpensEditorOnBack(t *testing.T) {
	m := New(usecasetest.FakeService{}, "Deutsch")
	m.state = stateAddInput
	m.input.SetValue("  Quark ")

	m.do(actManual)

	if m.state != stateAddEdit || m.editFocus != 1 || !m.manualEdit {
		t.Fatalf("state=%d focus=%d manual=%v, want edit/1/true", m.state, m.editFocus, m.manualEdit)
	}

	if m.editFront.Value() != "Quark" {
		t.Fatalf("Front = %q, want Quark", m.editFront.Value())
	}
}
```

- [ ] **Step 2: Убедиться, что тесты падают**

Run: `go test ./internal/tui/ -run 'TestKeyActionMapping|TestDoBack|TestDoManual'`
Expected: FAIL компиляции — `undefined: actSelect`, `m.keyAction undefined`, `m.do undefined`.

- [ ] **Step 3: Создать `internal/tui/actions.go`**

```go
package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"anki/internal/flashcard"
)

// action is a user intent, independent of how it was triggered. Key presses
// (keys.go) and taps (mouse.go) are both translated into actions and executed by
// do, so a key and its button can never behave differently.
type action int

const (
	actNone       action = iota
	actSelect            // confirm the highlighted deck/mode list item
	actBack              // go back / cancel on the current screen
	actQuit              // leave the program
	actLookup            // look the typed word up in the dictionary
	actManual            // skip the dictionary and edit a blank card
	actClear             // clear the word input
	actAdd               // write the previewed note to Anki
	actEdit              // open the editor seeded from the preview
	actSave              // commit the editor back into the preview
	actFocusFront        // focus the Front field of the editor
	actFocusBack         // focus the Back field of the editor
	actNextWord          // leave the result screen for the next word
	actToggle            // toggle the suggestion under the cursor
	actApply             // apply the selected suggestions
	actMenu              // return from the scan summary to the mode picker
)

// do executes an action on the current screen. Callers only pass actions that
// are valid for the current state (keyAction and buttons guarantee that).
func (m *Model) do(act action) (tea.Model, tea.Cmd) {
	switch act {
	case actQuit:
		return m, tea.Quit
	case actSelect:
		return m.selectCurrent()
	case actBack:
		return m.back()
	case actLookup:
		return m.lookup()
	case actManual:
		lemma := strings.TrimSpace(m.input.Value())
		if lemma == "" {
			return m, nil
		}

		return m.enterManualEdit(lemma)
	case actClear:
		m.input.Reset()
		return m, nil
	case actAdd:
		m.state = stateAddSaving
		return m, tea.Batch(m.spinner.Tick, addNoteCmd(m.svc, m.deck, m.previewNote))
	case actEdit:
		return m.enterEdit()
	case actSave:
		return m.saveEdit()
	case actFocusFront:
		m.editFocus = 0
		return m, m.focusEditField()
	case actFocusBack:
		m.editFocus = 1
		return m, m.focusEditField()
	case actNextWord:
		// On failure (e.g. the word was not found) keep the word so it can be
		// fixed; on success start fresh.
		return m.returnToInput(m.lastErr != nil)
	case actToggle:
		m.toggleCurrent()
		return m, nil
	case actApply:
		chosen := m.chosenSuggestions()
		m.state = stateApplyLoading

		return m, tea.Batch(m.spinner.Tick, applyCmd(m.svc, chosen))
	case actMenu:
		m.state = stateModePick
		return m, nil
	case actNone:
	}

	return m, nil
}

// selectCurrent confirms the highlighted item of the deck or mode picker.
func (m *Model) selectCurrent() (tea.Model, tea.Cmd) {
	switch m.state {
	case stateDeckPick:
		if it, ok := m.deckList.SelectedItem().(listItem); ok {
			m.deck = flashcard.DeckName(it.title)
			m.state = stateModePick
		}
	case stateModePick:
		if it, ok := m.modeList.SelectedItem().(listItem); ok {
			return m.startMode(it.title)
		}
	default:
	}

	return m, nil
}

// back leaves the current screen for the previous one.
func (m *Model) back() (tea.Model, tea.Cmd) {
	switch m.state {
	case stateModePick:
		if !m.hasDefaultDeck {
			m.state = stateDeckPick
		}
	case stateAddInput:
		m.input.Blur()
		m.state = stateModePick
	case stateAddPreview:
		// Discard the preview but keep the word so it can be corrected.
		return m.returnToInput(true)
	case stateAddEdit:
		m.editFront.Blur()
		m.editBack.Blur()

		// Manual entry has no preview to fall back to — go straight back to the
		// word input, keeping the typed word so it can be retried.
		if m.manualEdit {
			return m.returnToInput(true)
		}

		m.state = stateAddPreview
	case stateScanList:
		m.state = stateModePick
	default:
	}

	return m, nil
}

// lookup submits the typed word to the dictionary.
func (m *Model) lookup() (tea.Model, tea.Cmd) {
	lemma := strings.TrimSpace(m.input.Value())
	if lemma == "" {
		return m, nil
	}

	m.lastLemma = lemma
	m.state = stateAddLoading

	return m, tea.Batch(m.spinner.Tick, previewWordCmd(m.svc, lemma))
}

// saveEdit commits the editor fields into previewNote and returns to the preview.
func (m *Model) saveEdit() (tea.Model, tea.Cmd) {
	m.previewNote.Front = strings.TrimSpace(m.editFront.Value())
	m.previewNote.Back = strings.TrimRight(m.editBack.Value(), "\n")
	m.editFront.Blur()
	m.editBack.Blur()
	m.state = stateAddPreview

	return m, nil
}

// toggleCurrent flips the selection of the suggestion under the cursor; skipped
// suggestions cannot be selected.
func (m *Model) toggleCurrent() {
	if len(m.suggestions) > 0 && !m.suggestions[m.cursor].Skipped {
		m.selected[m.cursor] = !m.selected[m.cursor]
	}
}
```

- [ ] **Step 4: Создать `internal/tui/keys.go`**

```go
package tui

import tea "github.com/charmbracelet/bubbletea"

// handleKey routes a key press: keys bound to an action go through do, the rest
// are forwarded to the focused component of the active screen.
func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if act, ok := m.keyAction(msg); ok {
		return m.do(act)
	}

	return m.forwardKey(msg)
}

// keyAction maps a key press on the current screen to an action.
func (m *Model) keyAction(msg tea.KeyMsg) (action, bool) {
	key := msg.String()

	switch m.state {
	case stateDeckPick:
		if key == "enter" {
			return actSelect, true
		}
	case stateModePick:
		switch key {
		case "enter":
			return actSelect, true
		case "esc":
			return actBack, true
		}
	case stateAddInput:
		switch key {
		case "enter":
			return actLookup, true
		case "ctrl+e":
			return actManual, true
		case "ctrl+u":
			return actClear, true
		case "esc":
			return actBack, true
		}
	case stateAddPreview:
		switch key {
		case "enter", "y":
			return actAdd, true
		case "e":
			return actEdit, true
		case "esc", "n":
			return actBack, true
		}
	case stateAddEdit:
		return m.editKeyAction(key)
	case stateAddResult:
		return actNextWord, true // any key
	case stateScanList:
		switch key {
		case " ":
			return actToggle, true
		case "a":
			return actApply, true
		case "esc":
			return actBack, true
		}
	case stateScanSummary:
		return actMenu, true // any key
	case stateAddLoading, stateAddSaving, stateScanLoading, stateApplyLoading:
		// Input is ignored while a Service call is in flight.
	}

	return actNone, false
}

// editKeyAction maps editor keys; everything else is typed into the focused field.
func (m *Model) editKeyAction(key string) (action, bool) {
	switch key {
	case "esc":
		return actBack, true
	case "ctrl+s":
		return actSave, true
	case "tab", "shift+tab":
		if m.editFocus == 0 {
			return actFocusBack, true
		}

		return actFocusFront, true
	}

	return actNone, false
}

// forwardKey hands a key without an action to the active component.
func (m *Model) forwardKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch m.state {
	case stateDeckPick:
		m.deckList, cmd = m.deckList.Update(msg)
	case stateModePick:
		m.modeList, cmd = m.modeList.Update(msg)
	case stateAddInput:
		m.input, cmd = m.input.Update(msg)
	case stateAddEdit:
		if m.editFocus == 0 {
			m.editFront, cmd = m.editFront.Update(msg)
		} else {
			m.editBack, cmd = m.editBack.Update(msg)
		}
	case stateScanList:
		switch msg.String() {
		case "up", "k":
			m.moveScanCursor(-1)
		case "down", "j":
			m.moveScanCursor(1)
		}
	default:
	}

	return m, cmd
}

// moveScanCursor moves the suggestion cursor by delta, clamped to the list.
func (m *Model) moveScanCursor(delta int) {
	if len(m.suggestions) == 0 {
		return
	}

	m.cursor = min(max(m.cursor+delta, 0), len(m.suggestions)-1)
}
```

- [ ] **Step 5: Удалить старые обработчики из `model.go`**

Удалить целиком функции `handleKey` (`model.go:256-373`), `handleEditKey` (`:439-477`) и `handleScanKey` (`:492-517`) вместе с их комментариями. `Update` по-прежнему вызывает `m.handleKey(msg)` — теперь из `keys.go`. Удалить импорт, который станет неиспользуемым, если компилятор о нём сообщит (`strings` останется нужен для `View`).

- [ ] **Step 6: Прогнать все тесты пакета**

Run: `go test ./internal/tui/`
Expected: `ok  	anki/internal/tui` — проходят новые и **все существующие** тесты без изменений.

- [ ] **Step 7: Линтер и коммит**

Run: `task fmt && task lint`
Expected: без замечаний.

```bash
git add internal/tui/actions.go internal/tui/keys.go internal/tui/actions_test.go internal/tui/model.go
git commit -m "Route TUI keys through a shared action dispatcher" -m "Key presses map to actions executed by Model.do, so taps can reuse the same transitions. Keyboard behavior is unchanged." -m "Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

---

### Task 2: Enter в поле Front переводит фокус в Back

**Files:**
- Modify: `internal/tui/keys.go` (`editKeyAction`)
- Test: `internal/tui/actions_test.go`

- [ ] **Step 1: Написать падающий тест** (добавить в конец `actions_test.go`)

```go
func TestEditEnterInFrontMovesToBack(t *testing.T) {
	m := New(usecasetest.FakeService{}, "Deutsch")
	m.previewNote.Front = "der Hund"
	m.state = stateAddPreview
	m.do(actEdit)

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.state != stateAddEdit || m.editFocus != 1 {
		t.Fatalf("state=%d focus=%d, want edit with Back focused", m.state, m.editFocus)
	}

	if m.previewNote.Front != "der Hund" {
		t.Fatalf("enter must not save: Front = %q", m.previewNote.Front)
	}

	// Enter in Back is a newline, not an action.
	if _, ok := m.keyAction(tea.KeyMsg{Type: tea.KeyEnter}); ok {
		t.Fatalf("enter in Back should be forwarded to the textarea")
	}
}
```

- [ ] **Step 2: Убедиться, что тест падает**

Run: `go test ./internal/tui/ -run TestEditEnterInFrontMovesToBack`
Expected: FAIL — `focus=0, want edit with Back focused`.

- [ ] **Step 3: Реализация** — в `editKeyAction` (`keys.go`) добавить ветку перед `return actNone, false`:

```go
	case "enter":
		// Enter in the single-line Front field moves on to Back; in Back it is
		// a newline and is forwarded to the textarea.
		if m.editFocus == 0 {
			return actFocusBack, true
		}
```

(ветка `case "enter":` ставится внутрь `switch key` рядом с `"tab", "shift+tab"`.)

- [ ] **Step 4: Прогнать тесты**

Run: `go test ./internal/tui/`
Expected: `ok`.

- [ ] **Step 5: Коммит**

```bash
git add internal/tui/keys.go internal/tui/actions_test.go
git commit -m "Move editor focus to Back on Enter in Front" -m "Gives on-screen keyboards without Tab a way to switch fields." -m "Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

---

### Task 3: Кнопки в футере и менеджер зон

**Files:**
- Create: `internal/tui/buttons.go`, `internal/tui/zones_test.go`, `internal/tui/buttons_test.go`
- Modify: `internal/tui/model.go` (поле `zones`, `New`, `setSize`, `View`→`render`, все `m.hints(...)`, удалить `hints`), `internal/tui/styles.go`, `go.mod`, `go.sum`

- [ ] **Step 1: Подключить зависимость**

Run: `go get github.com/lrstanley/bubblezone@v1.0.0`
Expected: `go: added github.com/lrstanley/bubblezone v1.0.0`; версии bubbletea/lipgloss не меняются (bubblezone требует bubbletea v1.3.4 — ниже текущей v1.3.10).

- [ ] **Step 2: Тестовые хелперы** — создать `internal/tui/zones_test.go`:

```go
package tui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// sentinelZone is appended after the rendered screen. bubblezone applies zone
// updates in order on one goroutine, so once the sentinel is visible every zone
// of that render (and of all earlier renders) has been applied.
const sentinelZone = "test-sentinel"

// scanAndSettle scans view plus a trailing sentinel and waits until the sentinel
// zone has been recorded.
func scanAndSettle(t *testing.T, m *Model, view string) {
	t.Helper()

	m.zones.Clear(sentinelZone)
	_ = m.zones.Scan(view + "\n" + m.zones.Mark(sentinelZone, "."))

	deadline := time.Now().Add(time.Second)
	for m.zones.Get(sentinelZone).IsZero() {
		if time.Now().After(deadline) {
			t.Fatalf("zone sentinel never appeared")
		}

		time.Sleep(time.Millisecond)
	}
}

// zoneCenter renders the current screen and returns the centre cell of zone id.
// Earlier renders are drained first, then the id is cleared, so a stale copy
// from a previous screen can never be returned.
func zoneCenter(t *testing.T, m *Model, id string) (int, int) {
	t.Helper()

	scanAndSettle(t, m, "") // drain updates queued by earlier renders
	m.zones.Clear(id)
	scanAndSettle(t, m, m.render())

	z := m.zones.Get(id)
	if z.IsZero() {
		t.Fatalf("zone %q is not on the current screen", id)
	}

	return (z.StartX + z.EndX) / 2, (z.StartY + z.EndY) / 2
}

// tap renders the screen and sends a left-button release in the centre of id.
func tap(t *testing.T, m *Model, id string) (*Model, tea.Cmd) {
	t.Helper()

	x, y := zoneCenter(t, m, id)

	return update(t, m, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft})
}

func buttonIDs(bs []button) []string {
	ids := make([]string, 0, len(bs))
	for _, b := range bs {
		ids = append(ids, b.id)
	}

	return ids
}
```

- [ ] **Step 3: Написать падающие тесты** — создать `internal/tui/buttons_test.go`:

```go
package tui

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"anki/internal/deckbuilder/usecase/usecasetest"
)

func TestButtonsPerState(t *testing.T) {
	tests := []struct {
		name        string
		defaultDeck string
		st          state
		want        []string
	}{
		{"deck pick", "", stateDeckPick, []string{"quit"}},
		{"mode pick", "", stateModePick, []string{"back", "quit"}},
		{"mode pick with flag deck", "Deutsch", stateModePick, []string{"quit"}},
		{"input", "Deutsch", stateAddInput, []string{"lookup", "manual", "clear", "back"}},
		{"preview", "Deutsch", stateAddPreview, []string{"add", "edit", "cancel"}},
		{"edit", "Deutsch", stateAddEdit, []string{"save", "cancel"}},
		{"result", "Deutsch", stateAddResult, []string{"next"}},
		{"scan list", "Deutsch", stateScanList, []string{"apply", "back"}},
		{"summary", "Deutsch", stateScanSummary, []string{"menu"}},
		{"loading", "Deutsch", stateAddLoading, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New(usecasetest.FakeService{}, tt.defaultDeck)
			m.state = tt.st

			if got := buttonIDs(m.buttons()); !slices.Equal(got, tt.want) {
				t.Fatalf("buttons = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestButtonsWrapOnNarrowWidth(t *testing.T) {
	m := New(usecasetest.FakeService{}, "Deutsch")
	m.state = stateAddInput

	m.setSize(120, 30)

	if h := lipgloss.Height(m.renderButtons(m.buttons())); h != 3 {
		t.Fatalf("wide footer height = %d, want 3 (one row)", h)
	}

	m.setSize(40, 30)

	footer := m.renderButtons(m.buttons())
	if h := lipgloss.Height(footer); h != 6 {
		t.Fatalf("narrow footer height = %d, want 6 (two rows)", h)
	}

	if w := lipgloss.Width(footer); w > 40 {
		t.Fatalf("narrow footer width = %d, want <= 40", w)
	}
}

func TestViewRecordsButtonZonesAndStripsMarkers(t *testing.T) {
	m := New(usecasetest.FakeService{}, "Deutsch")
	m.setSize(100, 30)
	m.state = stateAddInput

	out := m.View()
	if regexp.MustCompile(`\x1b\[\d+z`).MatchString(out) {
		t.Fatalf("View output still contains zone markers: %q", out)
	}

	for _, label := range []string{"Lookup", "Manual", "Clear", "Back"} {
		if !strings.Contains(out, label) {
			t.Fatalf("View missing button %q:\n%s", label, out)
		}
	}

	if _, y := zoneCenter(t, m, "btn-lookup"); y < 4 {
		t.Fatalf("btn-lookup at row %d, want below the title and input", y)
	}
}
```

- [ ] **Step 4: Убедиться, что тесты падают**

Run: `go test ./internal/tui/ -run 'TestButtons|TestViewRecords'`
Expected: FAIL компиляции — `undefined: button`, `m.zones undefined`, `m.buttons undefined`.

- [ ] **Step 5: Стили** — в `internal/tui/styles.go`:

В структуре `Styles` заменить строку `KeyHint     lipgloss.Style // key/binding hints in the footer` на:

```go
	Button      lipgloss.Style // tappable footer button: rounded border + label
	ButtonKey   lipgloss.Style // keyboard shortcut shown faintly inside a button
```

В `DefaultStyles()` заменить `KeyHint: lipgloss.NewStyle().Foreground(colFaint).Bold(true),` на:

```go
		Button: lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(colPurple).
			Foreground(lipgloss.AdaptiveColor{Dark: "#D5D8E0", Light: "#3A3D45"}).
			Bold(true).
			Padding(0, 1),
		ButtonKey: lipgloss.NewStyle().Foreground(colFaint),
```

- [ ] **Step 6: Создать `internal/tui/buttons.go`**

```go
package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// zoneButton prefixes the bubblezone id of every footer button.
const zoneButton = "btn-"

// buttonGap is the number of blank columns between two buttons in a row.
const buttonGap = 1

// button is one tappable control in the footer. key is the physical-keyboard
// shortcut shown faintly after the label ("" for none).
type button struct {
	id    string
	label string
	key   string
	act   action
}

var (
	btnQuit   = button{id: "quit", label: "Quit", key: "q", act: actQuit}
	btnBack   = button{id: "back", label: "Back", key: "esc", act: actBack}
	btnCancel = button{id: "cancel", label: "Cancel", key: "esc", act: actBack}
)

// buttons returns the footer buttons of the current screen. It is the single
// source for both rendering and mouse hit-testing.
func (m *Model) buttons() []button {
	switch m.state {
	case stateDeckPick:
		return []button{btnQuit}
	case stateModePick:
		if m.hasDefaultDeck {
			return []button{btnQuit}
		}

		return []button{btnBack, btnQuit}
	case stateAddInput:
		return []button{
			{id: "lookup", label: "Lookup", key: "⏎", act: actLookup},
			{id: "manual", label: "Manual", key: "^e", act: actManual},
			{id: "clear", label: "Clear", key: "^u", act: actClear},
			btnBack,
		}
	case stateAddPreview:
		return []button{
			{id: "add", label: "Add", key: "⏎", act: actAdd},
			{id: "edit", label: "Edit", key: "e", act: actEdit},
			btnCancel,
		}
	case stateAddEdit:
		return []button{{id: "save", label: "Save", key: "^s", act: actSave}, btnCancel}
	case stateAddResult:
		return []button{{id: "next", label: "Next word", act: actNextWord}}
	case stateScanList:
		return []button{m.applyButton(), btnBack}
	case stateScanSummary:
		return []button{{id: "menu", label: "Menu", act: actMenu}}
	case stateAddLoading, stateAddSaving, stateScanLoading, stateApplyLoading:
	}

	return nil
}

// applyButton shows how many suggestions will be applied.
func (m *Model) applyButton() button {
	label := fmt.Sprintf("Apply (%d)", len(m.chosenSuggestions()))
	return button{id: "apply", label: label, key: "a", act: actApply}
}

// listFooterButtons is the tallest footer the deck/mode pickers can show. The
// list height is sized against it so it never depends on the buttons it decides.
func listFooterButtons() []button {
	return []button{btnBack, btnQuit}
}

// renderButtons draws bordered 3-row buttons, wrapping to a new row when the
// next button would exceed the window width. Every button is marked as a zone.
func (m *Model) renderButtons(bs []button) string {
	if len(bs) == 0 {
		return ""
	}

	var (
		rows []string
		row  []string
		rowW int
	)

	for _, b := range bs {
		label := b.label
		if b.key != "" {
			label += " " + m.styles.ButtonKey.Render(b.key)
		}

		cell := m.zones.Mark(zoneButton+b.id, m.styles.Button.Render(label))
		w := lipgloss.Width(cell)

		if len(row) > 0 && m.width > 0 && rowW+buttonGap+w > m.width {
			rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, row...))
			row, rowW = nil, 0
		}

		if len(row) > 0 {
			row = append(row, strings.Repeat(" ", buttonGap))
			rowW += buttonGap
		}

		row = append(row, cell)
		rowW += w
	}

	rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, row...))

	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

// resizeLists sizes the deck and mode pickers to the space left above the
// footer (and one line for an error message).
func (m *Model) resizeLists() {
	if m.width == 0 || m.height == 0 {
		return
	}

	footer := lipgloss.Height(m.renderButtons(listFooterButtons()))
	listH := max(m.height-footer-1, 1)

	m.deckList.SetSize(m.width, listH)
	m.modeList.SetSize(m.width, listH)
}
```

- [ ] **Step 7: Изменения в `internal/tui/model.go`**

1. Импорт: добавить в группу сторонних пакетов `zone "github.com/lrstanley/bubblezone"`.
2. В `Model` после `styles Styles` добавить поле:

```go
	zones  *zone.Manager // records where tappable zones landed in the last View
```

3. В `New` в литерал `m := &Model{...}` добавить `zones: zone.New(),`.
4. В `setSize` заменить строки

```go
	listH := max(h-4, 1)

	m.deckList.SetSize(w, listH)
	m.modeList.SetSize(w, listH)
```

на

```go
	m.resizeLists()
```

5. Переименовать текущий метод `View()` в `render()` (комментарий: `// render draws the active screen with zone markers still in place.`) и добавить перед ним:

```go
// View renders the active screen and strips the zone markers, recording where
// each tappable zone landed so mouse events can be hit-tested.
func (m *Model) View() string {
	return m.zones.Scan(m.render())
}
```

6. В `render()` заменить ветки списков:

```go
	case stateDeckPick:
		return m.viewWithError(m.deckList.View()) + "\n" + m.renderButtons(m.buttons())
	case stateModePick:
		return m.modeList.View() + "\n" + m.renderButtons(m.buttons())
```

7. Заменить каждый вызов `m.hints(...)` на `m.renderButtons(m.buttons())` — в `viewAddInput`, `viewAddPreview`, `viewAddEdit`, `viewAddResult`, `viewScanList` (оба вызова: в ветке пустого списка и в конце), `viewScanSummary`.
8. Удалить метод `hints` целиком.

- [ ] **Step 8: Прогнать тесты**

Run: `go test ./internal/tui/`
Expected: `ok` — новые и все прежние тесты.

- [ ] **Step 9: Линтер и коммит**

Run: `go mod tidy && task fmt && task lint`
Expected: без замечаний (`go mod tidy` может также поправить пометки `// indirect` у прямых зависимостей — это допустимо).

```bash
git add go.mod go.sum internal/tui/buttons.go internal/tui/buttons_test.go internal/tui/zones_test.go internal/tui/model.go internal/tui/styles.go
git commit -m "Replace TUI key hints with bordered footer buttons" -m "Buttons come from Model.buttons() and are marked as bubblezone zones; View strips the markers. Narrow windows wrap buttons onto extra rows." -m "Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

---

### Task 4: Касания кнопок и полей редактора

**Files:**
- Create: `internal/tui/mouse.go`, `internal/tui/mouse_test.go`
- Modify: `internal/tui/model.go` (`Update`, `viewAddEdit`), `cmd/anki/main.go:58`

- [ ] **Step 1: Написать падающие тесты** — создать `internal/tui/mouse_test.go`:

```go
package tui

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"anki/internal/deckbuilder/usecase/usecasetest"
	"anki/internal/flashcard"
)

// inputScreen returns a sized model on the word-input screen.
func inputScreen(t *testing.T, svc usecasetest.FakeService) *Model {
	t.Helper()

	m := New(svc, "Deutsch")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if m.state != stateAddInput {
		t.Fatalf("state = %d, want stateAddInput", m.state)
	}

	return m
}

func TestTapLookupStartsPreview(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{
		PreviewWordFunc: func(_ context.Context, _ string) (flashcard.Note, error) {
			return flashcard.Note{Front: "der Hund"}, nil
		},
	})
	m.input.SetValue("Hund")

	m, cmd := tap(t, m, "btn-lookup")
	if m.state != stateAddLoading || cmd == nil {
		t.Fatalf("state = %d (cmd nil: %v), want stateAddLoading with a command", m.state, cmd == nil)
	}
}

func TestTapManualThenSave(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Quark")

	m, _ = tap(t, m, "btn-manual")
	if m.state != stateAddEdit || m.editFocus != 1 {
		t.Fatalf("state=%d focus=%d, want editor with Back focused", m.state, m.editFocus)
	}

	m.editBack.SetValue("творог")

	m, _ = tap(t, m, "btn-save")
	if m.state != stateAddPreview || m.previewNote.Back != "творог" {
		t.Fatalf("state=%d Back=%q, want preview with the edited Back", m.state, m.previewNote.Back)
	}
}

func TestTapEditorFieldsSwitchFocus(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Quark")
	m.do(actManual)

	m, _ = tap(t, m, "field-front")
	if m.editFocus != 0 {
		t.Fatalf("focus = %d after tapping Front, want 0", m.editFocus)
	}

	m, _ = tap(t, m, "field-back")
	if m.editFocus != 1 {
		t.Fatalf("focus = %d after tapping Back, want 1", m.editFocus)
	}
}

func TestTapPreviewAdd(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m, _ = update(t, m, previewDoneMsg{note: flashcard.Note{Front: "der Hund", Back: "собака"}})

	m, cmd := tap(t, m, "btn-add")
	if m.state != stateAddSaving || cmd == nil {
		t.Fatalf("state = %d, want stateAddSaving with a command", m.state)
	}
}

func TestTapResultNextWord(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m, _ = update(t, m, addDoneMsg{id: 7})

	m, _ = tap(t, m, "btn-next")
	if m.state != stateAddInput {
		t.Fatalf("state = %d, want stateAddInput", m.state)
	}
}

func TestTapOutsideZonesIsNoop(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	_ = m.View()

	m, _ = update(t, m, tea.MouseMsg{X: 0, Y: 0, Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft})
	if m.state != stateAddInput {
		t.Fatalf("state = %d, want stateAddInput after a tap on the title", m.state)
	}
}

func TestPressWithoutReleaseIsNoop(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Hund")

	x, y := zoneCenter(t, m, "btn-lookup")

	m, _ = update(t, m, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.state != stateAddInput {
		t.Fatalf("state = %d, want stateAddInput: only a release counts as a tap", m.state)
	}
}
```

- [ ] **Step 2: Убедиться, что тесты падают**

Run: `go test ./internal/tui/ -run 'TestTap|TestPress'`
Expected: FAIL — `TestTapLookupStartsPreview: state = 2 ... want stateAddLoading` (мышь пока не обрабатывается) и `zone "field-front" never appeared`.

- [ ] **Step 3: Создать `internal/tui/mouse.go`**

```go
package tui

import tea "github.com/charmbracelet/bubbletea"

// Zones of the editor fields; a tap focuses the field.
const (
	zoneFieldFront = "field-front"
	zoneFieldBack  = "field-back"
)

// handleMouse routes a mouse event. Only a left-button release counts as a tap.
// Only zones of the current screen are checked, so a stale zone from the
// previous screen can never fire.
func (m *Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Button != tea.MouseButtonLeft || msg.Action != tea.MouseActionRelease {
		return m, nil
	}

	for _, b := range m.buttons() {
		if m.zones.Get(zoneButton + b.id).InBounds(msg) {
			return m.do(b.act)
		}
	}

	return m.tapContent(msg)
}

// tapContent handles taps on screen content other than footer buttons.
func (m *Model) tapContent(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch m.state {
	case stateAddEdit:
		switch {
		case m.zones.Get(zoneFieldFront).InBounds(msg):
			return m.do(actFocusFront)
		case m.zones.Get(zoneFieldBack).InBounds(msg):
			return m.do(actFocusBack)
		}
	default:
	}

	return m, nil
}
```

- [ ] **Step 4: Подключить мышь в `Update` и пометить поля редактора**

В `Update` (`model.go`) перед `case tea.KeyMsg:` добавить:

```go
	case tea.MouseMsg:
		return m.handleMouse(msg)
```

В `viewAddEdit` заменить блок от `b.WriteString(m.fieldLabel("Front", ...))` до `b.WriteString(m.editBack.View())` (включительно) на:

```go
	b.WriteString(m.zones.Mark(zoneFieldFront,
		m.fieldLabel("Front", m.editFocus == 0)+"\n"+m.editFront.View()))
	b.WriteString("\n\n")

	b.WriteString(m.zones.Mark(zoneFieldBack,
		m.fieldLabel("Back", m.editFocus == 1)+"\n"+m.editBack.View()))
```

(строки `b.WriteString("\n\n")` и `b.WriteString(m.renderButtons(m.buttons()))` после этого блока остаются.)

- [ ] **Step 5: Включить мышь в программе** — `cmd/anki/main.go:58`:

```go
	program := tea.NewProgram(tui.New(svc, *deck), tea.WithAltScreen(), tea.WithMouseCellMotion())
```

- [ ] **Step 6: Прогнать тесты и сборку**

Run: `go test ./internal/tui/ && go build ./...`
Expected: `ok`, сборка без ошибок.

- [ ] **Step 7: Линтер и коммит**

Run: `task fmt && task lint`

```bash
git add internal/tui/mouse.go internal/tui/mouse_test.go internal/tui/model.go cmd/anki/main.go
git commit -m "Handle taps on TUI buttons and editor fields" -m "A left-button release inside a button zone runs its action; tapping Front/Back focuses that field. Mouse reporting is enabled in cmd/anki." -m "Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

---

### Task 5: Тап по строкам списков deck/режима, листание, колесо

**Files:**
- Create: `internal/tui/lists.go`, `internal/tui/lists_test.go`
- Modify: `internal/tui/model.go` (`New`), `internal/tui/actions.go` (константы и `do`), `internal/tui/buttons.go` (`buttons`, `listFooterButtons`), `internal/tui/mouse.go` (`handleMouse`, `tapContent`)

- [ ] **Step 1: Написать падающие тесты** — создать `internal/tui/lists_test.go`:

```go
package tui

import (
	"context"
	"fmt"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"anki/internal/deckbuilder"
	"anki/internal/deckbuilder/usecase/usecasetest"
	"anki/internal/flashcard"
)

// deckScreen returns a sized model on the deck picker with n decks D00..Dnn.
func deckScreen(t *testing.T, w, h, n int) *Model {
	t.Helper()

	decks := make([]flashcard.DeckName, n)
	for i := range decks {
		decks[i] = flashcard.DeckName(fmt.Sprintf("D%02d", i))
	}

	m := New(usecasetest.FakeService{}, "")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: w, Height: h})
	m, _ = update(t, m, decksMsg{decks: decks})

	return m
}

func TestTapDeckRowOpensModePick(t *testing.T) {
	m := deckScreen(t, 80, 30, 3)

	m, _ = tap(t, m, "deck-row-1")
	if m.state != stateModePick || m.deck != "D01" {
		t.Fatalf("state=%d deck=%q, want mode pick for D01", m.state, m.deck)
	}
}

func TestTapModeRowStartsScan(t *testing.T) {
	m := New(usecasetest.FakeService{
		ScanDeckFunc: func(_ context.Context, _ flashcard.DeckName) ([]deckbuilder.Suggestion, error) {
			return nil, nil
		},
	}, "Deutsch")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 30})

	m, cmd := tap(t, m, "mode-row-1")
	if m.state != stateScanLoading || cmd == nil {
		t.Fatalf("state = %d, want stateScanLoading with a command", m.state)
	}
}

func TestTapModeBackAndQuit(t *testing.T) {
	m := deckScreen(t, 80, 30, 2)
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	m, _ = tap(t, m, "btn-back")
	if m.state != stateDeckPick {
		t.Fatalf("state = %d, want stateDeckPick after Back", m.state)
	}

	_, cmd := tap(t, m, "btn-quit")
	if cmd == nil {
		t.Fatalf("Quit should return a command")
	}

	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("Quit command returned %T, want tea.QuitMsg", cmd())
	}
}

func TestDeckPageButtonsOnlyWithManyPages(t *testing.T) {
	m := deckScreen(t, 80, 14, 1)
	if slices.Contains(buttonIDs(m.buttons()), "next-page") {
		t.Fatalf("single page must not show page buttons: %v", buttonIDs(m.buttons()))
	}

	m = deckScreen(t, 80, 14, 20)
	if got := buttonIDs(m.buttons()); !slices.Equal(got, []string{"prev-page", "next-page", "quit"}) {
		t.Fatalf("buttons = %v, want prev-page, next-page, quit", got)
	}

	m, _ = tap(t, m, "btn-next-page")
	if m.deckList.Paginator.Page != 1 {
		t.Fatalf("page = %d, want 1 after Next", m.deckList.Paginator.Page)
	}
}

func TestWheelMovesDeckCursor(t *testing.T) {
	m := deckScreen(t, 80, 30, 3)

	m, _ = update(t, m, tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if m.deckList.Index() != 1 {
		t.Fatalf("index = %d, want 1 after wheel down", m.deckList.Index())
	}

	m, _ = update(t, m, tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress})
	if m.deckList.Index() != 0 {
		t.Fatalf("index = %d, want 0 after wheel up", m.deckList.Index())
	}
}

func TestDeckListLeavesRoomForButtons(t *testing.T) {
	m := deckScreen(t, 80, 20, 20)

	if h := lipgloss.Height(m.View()); h > 20 {
		t.Fatalf("deck screen is %d rows, want <= 20", h)
	}
}
```

- [ ] **Step 2: Убедиться, что тесты падают**

Run: `go test ./internal/tui/ -run 'TestTapDeck|TestTapMode|TestDeckPage|TestWheelMovesDeck|TestDeckListLeaves'`
Expected: FAIL — `zone "deck-row-1" never appeared`, `buttons = [quit], want prev-page, next-page, quit`, `index = 0, want 1`.

- [ ] **Step 3: Константы листания** — в `actions.go` дописать в конец блока констант `action`:

```go
	actPrevPage // previous page of the active list
	actNextPage // next page of the active list
```

и в `do` перед `case actNone:` добавить:

```go
	case actPrevPage:
		m.page(-1)
		return m, nil
	case actNextPage:
		m.page(1)
		return m, nil
```

- [ ] **Step 4: Создать `internal/tui/lists.go`**

```go
package tui

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	zone "github.com/lrstanley/bubblezone"
)

// Zone prefixes of list rows; the suffix is the row's index in VisibleItems.
const (
	zoneDeckRow = "deck-row-"
	zoneModeRow = "mode-row-"
)

var (
	btnPrevPage = button{id: "prev-page", label: "◀ Prev", act: actPrevPage}
	btnNextPage = button{id: "next-page", label: "Next ▶", act: actNextPage}
)

// zoneDelegate wraps the default list delegate and marks every rendered row as
// a tappable zone prefix+index.
type zoneDelegate struct {
	list.DefaultDelegate

	zones  *zone.Manager
	prefix string
}

func (d zoneDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	var b strings.Builder

	d.DefaultDelegate.Render(&b, m, index, item)
	fmt.Fprint(w, d.zones.Mark(d.prefix+strconv.Itoa(index), b.String()))
}

// pageButtons returns the Prev/Next buttons when the content spans pages.
func pageButtons(paged bool) []button {
	if !paged {
		return nil
	}

	return []button{btnPrevPage, btnNextPage}
}

// tappedRow returns the index of the row zone prefix+i (i < n) hit by msg.
func (m *Model) tappedRow(msg tea.MouseMsg, prefix string, n int) (int, bool) {
	for i := range n {
		if m.zones.Get(prefix + strconv.Itoa(i)).InBounds(msg) {
			return i, true
		}
	}

	return 0, false
}

// scroll moves the cursor of the active list one row per wheel step.
func (m *Model) scroll(delta int) (tea.Model, tea.Cmd) {
	switch m.state {
	case stateDeckPick:
		moveListCursor(&m.deckList, delta)
	case stateModePick:
		moveListCursor(&m.modeList, delta)
	default:
	}

	return m, nil
}

func moveListCursor(l *list.Model, delta int) {
	if delta < 0 {
		l.CursorUp()
	} else {
		l.CursorDown()
	}
}

// page flips the active list one page back (dir < 0) or forward.
func (m *Model) page(dir int) {
	switch m.state {
	case stateDeckPick:
		if dir < 0 {
			m.deckList.PrevPage()
		} else {
			m.deckList.NextPage()
		}
	default:
	}
}
```

- [ ] **Step 5: Делегат в `New`** (`model.go`)

В начале `New` (после `st := DefaultStyles()`) добавить `zones := zone.New()`. Заменить `deckList := list.New(nil, delegate, 0, 0)` на

```go
	deckList := list.New(nil, zoneDelegate{DefaultDelegate: delegate, zones: zones, prefix: zoneDeckRow}, 0, 0)
```

а у `modeList := list.New([]list.Item{...}, delegate, 0, 0)` заменить аргумент `delegate` на

```go
zoneDelegate{DefaultDelegate: delegate, zones: zones, prefix: zoneModeRow}
```

В литерале `m := &Model{...}` заменить `zones: zone.New(),` на `zones: zones,`.

- [ ] **Step 6: Кнопки** (`buttons.go`)

В `buttons()` заменить ветку `case stateDeckPick:` на

```go
	case stateDeckPick:
		return append(pageButtons(m.deckList.Paginator.TotalPages > 1), btnQuit)
```

и заменить тело `listFooterButtons` на

```go
	return []button{btnPrevPage, btnNextPage, btnBack, btnQuit}
```

- [ ] **Step 7: Мышь** (`mouse.go`)

Заменить `handleMouse` на:

```go
func (m *Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		return m.scroll(-1)
	case tea.MouseButtonWheelDown:
		return m.scroll(1)
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionRelease {
			return m, nil
		}
	default:
		return m, nil
	}

	for _, b := range m.buttons() {
		if m.zones.Get(zoneButton + b.id).InBounds(msg) {
			return m.do(b.act)
		}
	}

	return m.tapContent(msg)
}
```

(комментарий над функцией дополнить: `The wheel scrolls lists.`)

В `tapContent` перед `case stateAddEdit:` добавить:

```go
	case stateDeckPick:
		if i, ok := m.tappedRow(msg, zoneDeckRow, len(m.deckList.VisibleItems())); ok {
			m.deckList.Select(i)
			return m.do(actSelect)
		}
	case stateModePick:
		if i, ok := m.tappedRow(msg, zoneModeRow, len(m.modeList.VisibleItems())); ok {
			m.modeList.Select(i)
			return m.do(actSelect)
		}
```

- [ ] **Step 8: Прогнать тесты**

Run: `go test ./internal/tui/`
Expected: `ok`. Если `TestDeckPageButtonsOnlyWithManyPages` с 1 deck всё же видит несколько страниц — проверьте, что `resizeLists` вызывается из `setSize` (Task 3, Step 7.4).

- [ ] **Step 9: Линтер и коммит**

Run: `task fmt && task lint`

```bash
git add internal/tui/lists.go internal/tui/lists_test.go internal/tui/model.go internal/tui/actions.go internal/tui/buttons.go internal/tui/mouse.go
git commit -m "Make deck and mode list rows tappable" -m "Rows are bubblezone zones via a delegate wrapper; Prev/Next buttons page long deck lists and the wheel moves the cursor." -m "Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

---

### Task 6: Окно строк списка дополнений

**Files:**
- Create: `internal/tui/scanlist.go`, `internal/tui/scanlist_test.go`
- Modify: `internal/tui/model.go` (поле `scanOffset`, `setSuggestions`, `setSize`, `viewScanList`), `internal/tui/keys.go` (удалить `moveScanCursor`), `internal/tui/buttons.go`, `internal/tui/lists.go` (`scroll`, `page`), `internal/tui/mouse.go` (`tapContent`)

- [ ] **Step 1: Написать падающие тесты** — создать `internal/tui/scanlist_test.go`:

```go
package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"anki/internal/deckbuilder"
	"anki/internal/deckbuilder/usecase/usecasetest"
)

func makeSuggestions(n int) []deckbuilder.Suggestion {
	out := make([]deckbuilder.Suggestion, n)
	for i := range out {
		out[i] = deckbuilder.Suggestion{NoteID: uint64(i + 1), Lemma: fmt.Sprintf("w%02d", i), Preview: "p"}
	}

	return out
}

// scanScreen returns a sized model on the suggestion list.
func scanScreen(t *testing.T, w, h int, s []deckbuilder.Suggestion) *Model {
	t.Helper()

	m := New(usecasetest.FakeService{
		ApplyFunc: func(_ context.Context, s []deckbuilder.Suggestion) (int, int, error) {
			return len(s), 0, nil
		},
	}, "Deutsch")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: w, Height: h})
	m, _ = update(t, m, scanDoneMsg{suggestions: s})

	return m
}

func TestScanWindowKeepsCursorVisible(t *testing.T) {
	m := scanScreen(t, 80, 15, makeSuggestions(30))

	if h := lipgloss.Height(m.View()); h > 15 {
		t.Fatalf("scan screen is %d rows, want <= 15", h)
	}

	for range 20 {
		m, _ = update(t, m, runes("j"))
	}

	win := m.scanWindow()
	if m.cursor != 20 || m.cursor < m.scanOffset || m.cursor >= m.scanOffset+win {
		t.Fatalf("cursor=%d offset=%d window=%d: cursor not visible", m.cursor, m.scanOffset, win)
	}

	out := m.View()
	if !strings.Contains(out, "w20") || strings.Contains(out, "w00") {
		t.Fatalf("window should show w20 and hide w00:\n%s", out)
	}
}

func TestScanNextPageMovesWindow(t *testing.T) {
	m := scanScreen(t, 80, 15, makeSuggestions(30))

	if got := buttonIDs(m.buttons()); !slices.Equal(got, []string{"prev-page", "next-page", "apply", "back"}) {
		t.Fatalf("buttons = %v, want prev-page, next-page, apply, back", got)
	}

	m, _ = tap(t, m, "btn-next-page")
	if m.cursor != m.scanWindow() || m.scanOffset == 0 {
		t.Fatalf("cursor=%d offset=%d, want cursor=%d and a shifted window", m.cursor, m.scanOffset, m.scanWindow())
	}
}

func TestScanPageButtonsHiddenWhenAllFit(t *testing.T) {
	m := scanScreen(t, 80, 30, makeSuggestions(3))

	if got := buttonIDs(m.buttons()); !slices.Equal(got, []string{"apply", "back"}) {
		t.Fatalf("buttons = %v, want apply, back", got)
	}
}

func TestTapScanRowTogglesSelection(t *testing.T) {
	s := makeSuggestions(3)
	s[2].Skipped = true
	s[2].Reason = "not found"
	m := scanScreen(t, 80, 30, s)

	m, _ = tap(t, m, "scan-row-1")
	if m.cursor != 1 || m.selected[1] {
		t.Fatalf("cursor=%d selected[1]=%v, want cursor 1 and row deselected", m.cursor, m.selected[1])
	}

	m, _ = tap(t, m, "scan-row-2")
	if m.cursor != 2 || m.selected[2] {
		t.Fatalf("cursor=%d selected[2]=%v, want cursor 2 and skipped row unselected", m.cursor, m.selected[2])
	}
}

func TestWheelMovesScanCursor(t *testing.T) {
	m := scanScreen(t, 80, 30, makeSuggestions(3))

	m, _ = update(t, m, tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, want 1 after wheel down", m.cursor)
	}
}

func TestTapApplyThenMenu(t *testing.T) {
	m := scanScreen(t, 80, 30, makeSuggestions(3))

	m, cmd := tap(t, m, "btn-apply")
	if m.state != stateApplyLoading || cmd == nil {
		t.Fatalf("state = %d, want stateApplyLoading with a command", m.state)
	}

	m, _ = update(t, m, applyDoneMsg{updated: 3})

	m, _ = tap(t, m, "btn-menu")
	if m.state != stateModePick {
		t.Fatalf("state = %d, want stateModePick", m.state)
	}
}
```

- [ ] **Step 2: Убедиться, что тесты падают**

Run: `go test ./internal/tui/ -run 'TestScan|TestTapScanRow|TestWheelMovesScan|TestTapApply'`
Expected: FAIL компиляции — `m.scanWindow undefined`, `m.scanOffset undefined`.

- [ ] **Step 3: Создать `internal/tui/scanlist.go`**

```go
package tui

import "github.com/charmbracelet/lipgloss"

// zoneScanRow prefixes the zone of each suggestion row; the suffix is its index.
const zoneScanRow = "scan-row-"

// scanChrome counts the rows of the suggestion screen besides the rows and the
// footer: the title, the blank line after it and the blank line before the footer.
const scanChrome = 3

// scanFooterButtons is the tallest footer the suggestion list can show; the row
// window is sized against it so it never depends on the buttons it decides.
func (m *Model) scanFooterButtons() []button {
	return []button{btnPrevPage, btnNextPage, m.applyButton(), btnBack}
}

// scanWindow is how many suggestion rows fit on screen. Before the first
// WindowSizeMsg every row is shown.
func (m *Model) scanWindow() int {
	if m.height == 0 {
		return len(m.suggestions)
	}

	footer := lipgloss.Height(m.renderButtons(m.scanFooterButtons()))

	return max(m.height-footer-scanChrome, 1)
}

// moveScanCursor moves the suggestion cursor by delta, clamped to the list, and
// keeps it inside the visible window.
func (m *Model) moveScanCursor(delta int) {
	if len(m.suggestions) == 0 {
		return
	}

	m.cursor = min(max(m.cursor+delta, 0), len(m.suggestions)-1)
	m.clampScanOffset()
}

// clampScanOffset shifts the window so the cursor stays visible.
func (m *Model) clampScanOffset() {
	win := m.scanWindow()

	if m.cursor < m.scanOffset {
		m.scanOffset = m.cursor
	}

	if m.cursor >= m.scanOffset+win {
		m.scanOffset = m.cursor - win + 1
	}
}
```

- [ ] **Step 4: Удалить старый `moveScanCursor`** из `internal/tui/keys.go` (функция и её комментарий в конце файла).

- [ ] **Step 5: Изменения в `model.go`**

1. В `Model` после `cursor int` добавить `scanOffset  int // first visible suggestion row`.
2. В `setSuggestions` после `m.cursor = 0` добавить `m.scanOffset = 0`.
3. В конце `setSize` добавить `m.clampScanOffset()`.
4. В `viewScanList` заменить цикл `for i, s := range m.suggestions { ... fmt.Fprintf(&b, "%s%s %s  %s\n", cursor, box, line, detail) }` на:

```go
	end := min(m.scanOffset+m.scanWindow(), len(m.suggestions))

	for i := m.scanOffset; i < end; i++ {
		s := m.suggestions[i]

		cursor := "  "
		if i == m.cursor {
			cursor = m.styles.Selected.Render("▌ ")
		}

		box := "[ ]"
		if s.Skipped {
			box = m.styles.Warn.Render("[-]")
		} else if m.selected[i] {
			box = m.styles.Checkbox.Render("[x]")
		}

		line := m.styles.Gender(articleOf(s)).Render(s.Lemma)

		detail := s.Preview
		if s.Skipped {
			detail = m.styles.Skipped.Render("skipped: " + s.Reason)
		}

		row := fmt.Sprintf("%s%s %s  %s", cursor, box, line, detail)
		b.WriteString(m.zones.Mark(zoneScanRow+strconv.Itoa(i), row))
		b.WriteString("\n")
	}
```

и добавить `"strconv"` в импорты stdlib.

- [ ] **Step 6: Кнопки, листание, колесо, тап**

`buttons.go`, ветка `case stateScanList:` в `buttons()`:

```go
	case stateScanList:
		paged := len(m.suggestions) > m.scanWindow()
		return append(pageButtons(paged), m.applyButton(), btnBack)
```

`lists.go`, в `scroll` перед `default:` добавить:

```go
	case stateScanList:
		m.moveScanCursor(delta)
```

`lists.go`, в `page` перед `default:` добавить:

```go
	case stateScanList:
		m.moveScanCursor(dir * m.scanWindow())
```

`mouse.go`, в `tapContent` перед `case stateAddEdit:` добавить:

```go
	case stateScanList:
		if i, ok := m.tappedRow(msg, zoneScanRow, len(m.suggestions)); ok {
			m.cursor = i
			m.clampScanOffset()

			return m.do(actToggle)
		}
```

- [ ] **Step 7: Прогнать тесты**

Run: `go test ./internal/tui/`
Expected: `ok` (включая прежние `TestScanFlow` и `TestScanToggleAndApplyEmpty`).

- [ ] **Step 8: Линтер и коммит**

Run: `task fmt && task lint`

```bash
git add internal/tui/scanlist.go internal/tui/scanlist_test.go internal/tui/model.go internal/tui/keys.go internal/tui/buttons.go internal/tui/lists.go internal/tui/mouse.go
git commit -m "Scroll the suggestion list and make its rows tappable" -m "Only the rows that fit above the footer are drawn; the window follows the cursor, Prev/Next page through it and a tap toggles a row." -m "Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

---

### Task 7: Документация

**Files:**
- Modify: `docs/functional-spec.md`, `docs/implementation-plan.md`, `README.md`, `docs/superpowers/specs/2026-11-24-touch-screen-tui-design.md`

- [ ] **Step 1: `docs/functional-spec.md`**

1. В пункте 2 «Ввод слова» после первого предложения дописать: «Те же действия доступны кнопками `Lookup`, `Manual`, `Clear`, `Back`.» В пункте 4 «Предпросмотр» дописать: «(кнопки `Add`, `Edit`, `Cancel`)». В пункте 5 «Редактирование» дописать: «Без `tab`: Enter в поле Front переводит фокус в Back, тап по полю или его заголовку — фокус на это поле; кнопки `Save`, `Cancel`.»
2. Перед `### Оформление` вставить подраздел:

```markdown
### Сенсорный экран

Интерфейс полностью управляется касаниями — для сенсорных экранов с простой экранной
клавиатурой (Plasma, Sway), где нет `ctrl`, `shift`, `esc`, `tab` и стрелок. Экранная
клавиатура нужна только для набора текста. Все клавиши физической клавиатуры
работают как раньше.

- Внизу каждого экрана — кнопки в рамке (3 строки высотой); внутри кнопки рядом с
  подписью приглушённо указана клавиша (`Save ^s`). При нехватке ширины кнопки
  переносятся на следующий ряд.
- Тап засчитывается на отпускании пальца; тап мимо кнопок и строк ничего не делает.

| Экран | Касания |
| --- | --- |
| Выбор deck | тап по строке — выбрать; `◀ Prev` / `Next ▶` (если страниц больше одной); `Quit` |
| Выбор режима | тап по строке — запустить; `Back` (если deck не задан флагом); `Quit` |
| Ввод слова | `Lookup`, `Manual`, `Clear`, `Back` |
| Предпросмотр | `Add`, `Edit`, `Cancel` |
| Редактор | тап по полю — фокус; `Save`, `Cancel` |
| Результат | `Next word` |
| Список дополнений | тап по строке — отметить/снять; `◀ Prev` / `Next ▶` (если строки не помещаются); `Apply (N)`, `Back` |
| Итог | `Menu` |

Списки прокручиваются колесом мыши (протягиванием пальца). Список дополнений
показывает только строки, помещающиеся по высоте, и следует за курсором.

Требование к терминалу: касание должно передаваться приложению как клик мыши.
Проверено для alacritty ≥ 0.14. Выделение текста мышью в терминале — с зажатым Shift.
```

3. В разделе «Оформление» заменить «горячие клавиши в подсказках» на «кнопки и клавиши в них».

- [ ] **Step 2: `docs/implementation-plan.md`, раздел 5**

1. В списке зависимостей добавить строку `- github.com/lrstanley/bubblezone — зоны касаний (координаты отрисованных кнопок и строк)`.
2. В списке файлов пакета после `styles.go` добавить:

```markdown
- `actions.go` — тип `action` и `Model.do`: вся логика переходов. Клавиши и касания
  только переводят событие в действие, поэтому клавиша и кнопка не расходятся.
- `keys.go` — `keyAction` (клавиша → действие для текущего экрана) и `forwardKey`
  (остальное — в активный компонент).
- `buttons.go` — `button`, `Model.buttons()` (кнопки текущего экрана — единственный
  источник и для отрисовки, и для проверки попадания), `renderButtons` (рамка, перенос
  по ширине, каждая кнопка — зона `btn-<id>`), `resizeLists`.
- `mouse.go` — `handleMouse`: отпускание левой кнопки → кнопки текущего экрана, затем
  строки списков (`deck-row-<i>`, `mode-row-<i>`, `scan-row-<i>`) и поля редактора
  (`field-front`, `field-back`); колесо двигает курсор.
- `lists.go` — `zoneDelegate` (обёртка над `list.DefaultDelegate`, помечает строки),
  листание и прокрутка списков.
- `scanlist.go` — окно строк списка дополнений (`scanWindow`, `scanOffset`).

Модель держит собственный `*zone.Manager`; `View` = `zones.Scan(render())`. Высота
прокручиваемых областей считается по самому высокому возможному футеру экрана, чтобы
не зависеть от кнопок, которые она сама определяет. `cmd/anki` запускает программу с
`tea.WithMouseCellMotion()`.
```

3. В описании состояний: в п. 5 дописать «(кнопки `Add`/`Edit`/`Cancel`)», в п. 9 заменить «`list` с чекбоксами» на «список с чекбоксами и окном прокрутки; тап по строке — отметить/снять».

- [ ] **Step 3: `README.md`**

В `## Features` после пункта **Meaningful color** добавить:

```markdown
- **Touch-friendly** — every action is a tappable button, so the TUI works on a
  touch screen with a simple on-screen keyboard (no Ctrl/Esc/Tab needed). Needs a
  terminal that reports touch as mouse clicks (e.g. alacritty ≥ 0.14); hold Shift
  to select text with the mouse.
```

- [ ] **Step 4: Спецификация** (`docs/superpowers/specs/2026-11-24-touch-screen-tui-design.md`)

1. В разделе «Действия» заменить список констант на фактический: `actSelect`, `actBack`, `actQuit`, `actLookup`, `actManual`, `actClear`, `actAdd`, `actEdit`, `actSave`, `actFocusFront`, `actFocusBack`, `actNextWord`, `actToggle`, `actApply`, `actMenu`, `actPrevPage`, `actNextPage`; дописать: «Кнопки `Back` и `Cancel` обе вызывают `actBack`; `actSelect` — подтверждение пункта списка deck/режима, `actToggle` — отметка строки дополнения.»
2. В «Изменения в существующем коде», пункт «Высота списков», заменить «при `tea.WindowSizeMsg` и при смене экрана» на «при `tea.WindowSizeMsg`, по самому высокому возможному футеру экрана».
3. В «Открытый технический вопрос» заменить текст на: «Проверено: `Scan` асинхронный (канал + одна горутина, порядок сохраняется). Тестовый хелпер `zoneCenter` дописывает в конец отрисовки зону-маркер и ждёт её появления (до 1 с) — после этого все зоны отрисовки применены.»
4. Статус в шапке: «реализован».

- [ ] **Step 5: Коммит**

```bash
git add docs/functional-spec.md docs/implementation-plan.md README.md docs/superpowers/specs/2026-11-24-touch-screen-tui-design.md
git commit -m "Document touch-screen support in the TUI" -m "Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

---

### Task 8: Итоговая проверка

- [ ] **Step 1: Полный прогон**

Run: `task test && task lint && task build`
Expected: все тесты `ok`, линтер без замечаний, сборка без ошибок.

- [ ] **Step 2: Повторный прогон тестов касаний на гонки**

Run: `go test -race -count=5 ./internal/tui/`
Expected: `ok` во всех прогонах (проверка, что ожидание асинхронных зон в `zoneCenter` не даёт нестабильных результатов).

- [ ] **Step 3: Ручная проверка на устройстве (выполняет пользователь)**

Запустить `task run` в alacritty и в kitty — под Plasma и под Sway — и проверить:

1. Тап по каждой кнопке экрана ввода (`Lookup`, `Manual`, `Clear`, `Back`) срабатывает.
2. Тап по строке deck и строке режима открывает следующий экран.
3. Протягивание пальцем прокручивает список deck и список дополнений.
4. При фокусе в поле ввода появляется экранная клавиатура; окно сжимается, кнопки остаются видимыми.
5. В редакторе тап по полю Front/Back переводит фокус; `Save` возвращает в предпросмотр.

- [ ] **Step 4: Зафиксировать результат по kitty**

В подразделе «Сенсорный экран» `docs/functional-spec.md` заменить фразу «Проверено для alacritty ≥ 0.14.» на фактический результат, например «Проверено: alacritty ≥ 0.14 — работает; kitty — <работает / касания не передаются>.»

```bash
git add docs/functional-spec.md
git commit -m "Record touch support results per terminal" -m "Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```
