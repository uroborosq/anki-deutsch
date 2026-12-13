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
	case stateAddVariants:
		switch key {
		case "enter":
			return actAdd, true
		case " ":
			return actToggle, true
		case "e":
			return actEdit, true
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
		case "v":
			return actVariant, true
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

// editFocusActions are the focus actions of the editor fields, indexed by
// editFocus, in tab order.
var editFocusActions = [...]action{actFocusFront, actFocusBack, actFocusTranslation}

// editKeyAction maps editor keys; everything else is typed into the focused field.
func (m *Model) editKeyAction(key string) (action, bool) {
	switch key {
	case "esc":
		return actBack, true
	case "ctrl+s":
		return actSave, true
	case "tab":
		return editFocusActions[(m.editFocus+1)%len(editFocusActions)], true
	case "shift+tab":
		return editFocusActions[(m.editFocus+len(editFocusActions)-1)%len(editFocusActions)], true
	case "enter":
		// Enter in the single-line Front field moves on to Back; in Back it is
		// a newline and is forwarded to the textarea; in Translation it does
		// nothing.
		if m.editFocus == 0 {
			return actFocusBack, true
		}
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
		return m.forwardInputKey(msg)
	case stateAddVariants:
		switch msg.String() {
		case "up", "k":
			m.moveVariantCursor(-1)
		case "down", "j":
			m.moveVariantCursor(1)
		}
	case stateAddEdit:
		switch m.editFocus {
		case 0:
			m.editFront, cmd = m.editFront.Update(msg)
		case 2:
			m.editTranslation, cmd = m.editTranslation.Update(msg)
		default:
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

// forwardInputKey handles a key on the word input: up/down move the completion
// highlight, anything else is typed into the field, and a change of the text
// requests new completions.
func (m *Model) forwardInputKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "down":
		m.moveHighlight(1)
		return m, nil
	case "up":
		m.moveHighlight(-1)
		return m, nil
	}

	before := m.input.Value()

	var cmd tea.Cmd

	m.input, cmd = m.input.Update(msg)
	if m.input.Value() != before {
		cmd = tea.Batch(cmd, m.inputChanged())
	}

	return m, cmd
}
