package tui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"anki/internal/deckbuilder/usecase/usecasetest"
	"anki/internal/flashcard"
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
		{"edit tab from back", stateAddEdit, 1, tea.KeyMsg{Type: tea.KeyTab}, actFocusTranslation, true},
		{"edit tab from translation", stateAddEdit, 2, tea.KeyMsg{Type: tea.KeyTab}, actFocusFront, true},
		{"edit shift+tab from back", stateAddEdit, 1, tea.KeyMsg{Type: tea.KeyShiftTab}, actFocusFront, true},
		{"edit shift+tab from front", stateAddEdit, 0, tea.KeyMsg{Type: tea.KeyShiftTab}, actFocusTranslation, true},
		{"edit shift+tab from translation", stateAddEdit, 2, tea.KeyMsg{Type: tea.KeyShiftTab}, actFocusBack, true},
		{"edit enter in translation", stateAddEdit, 2, tea.KeyMsg{Type: tea.KeyEnter}, actNone, false},
		{"edit letter", stateAddEdit, 0, runes("x"), actNone, false},
		{"result any", stateAddResult, 0, runes("x"), actNextWord, true},
		{"scan space", stateScanList, 0, tea.KeyMsg{Type: tea.KeySpace}, actToggle, true},
		{"scan a", stateScanList, 0, runes("a"), actApply, true},
		{"scan esc", stateScanList, 0, tea.KeyMsg{Type: tea.KeyEsc}, actBack, true},
		{"scan j", stateScanList, 0, runes("j"), actNone, false},
		{"scan v", stateScanList, 0, runes("v"), actVariant, true},
		{"variants enter", stateAddVariants, 0, tea.KeyMsg{Type: tea.KeyEnter}, actAdd, true},
		{"variants space", stateAddVariants, 0, tea.KeyMsg{Type: tea.KeySpace}, actToggle, true},
		{"variants e", stateAddVariants, 0, runes("e"), actEdit, true},
		{"variants esc", stateAddVariants, 0, tea.KeyMsg{Type: tea.KeyEsc}, actBack, true},
		{"variants down", stateAddVariants, 0, tea.KeyMsg{Type: tea.KeyDown}, actNone, false},
		{"input down", stateAddInput, 0, tea.KeyMsg{Type: tea.KeyDown}, actNone, false},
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
		{"variants to input", "Deutsch", func(m *Model) { m.state = stateAddVariants }, stateAddInput},
		{"variant edit to variants", "Deutsch", func(m *Model) {
			m.state = stateAddEdit
			m.variantEdit = true
		}, stateAddVariants},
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

func TestDoManualFocusesBackField(t *testing.T) {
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

func TestDoAnkiWritesOnlyFromTheirScreen(t *testing.T) {
	m := New(usecasetest.FakeService{}, "Deutsch")
	m.state = stateAddInput

	if _, cmd := m.do(actAdd); cmd != nil || m.state != stateAddInput {
		t.Fatalf("actAdd outside preview must be a no-op (state=%d)", m.state)
	}

	m.state = stateModePick
	if _, cmd := m.do(actApply); cmd != nil || m.state != stateModePick {
		t.Fatalf("actApply outside the scan list must be a no-op (state=%d)", m.state)
	}
}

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

func TestBackToDeckPickClearsStaleError(t *testing.T) {
	m := New(usecasetest.FakeService{}, "")
	m, _ = update(t, m, decksMsg{decks: []flashcard.DeckName{"A", "B"}})
	m.state = stateModePick
	m.lastErr = errors.New("old")

	m.do(actBack)

	if m.state != stateDeckPick || m.lastErr != nil || strings.Contains(m.render(), "old") {
		t.Fatalf("state=%d lastErr=%v, want deck picker without the old error", m.state, m.lastErr)
	}
}
