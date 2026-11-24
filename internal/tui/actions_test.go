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
