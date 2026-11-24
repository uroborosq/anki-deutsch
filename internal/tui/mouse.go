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
