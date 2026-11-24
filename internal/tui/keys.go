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
	case "enter":
		// Enter in the single-line Front field moves on to Back; in Back it is
		// a newline and is forwarded to the textarea.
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
