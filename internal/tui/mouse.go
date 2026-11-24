package tui

import tea "github.com/charmbracelet/bubbletea"

// Zones of the editor fields; a tap focuses the field.
const (
	zoneFieldFront = "field-front"
	zoneFieldBack  = "field-back"
)

// target is what a tap at a cell activates: the zone it hit and the action.
type target struct {
	zone string
	act  action
}

// handleMouse routes a mouse event. A tap is a left press followed by a release
// (left, or none for X10 encoding) in the same zone; a release that lands in a
// different zone than its press is ignored, so a finger slipping from one
// control onto another fires nothing. A release with no preceding press is
// accepted, for terminals that report only releases. Other buttons, motion and
// wheel events are ignored.
func (m *Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress:
		m.pressSeen = true
		m.pressedZone = ""

		if t, ok := m.hitTest(msg); ok {
			m.pressedZone = t.zone
		}

		return m, nil
	case msg.Action == tea.MouseActionRelease &&
		(msg.Button == tea.MouseButtonLeft || msg.Button == tea.MouseButtonNone):
		pressSeen, pressedZone := m.pressSeen, m.pressedZone
		m.pressSeen, m.pressedZone = false, ""

		t, ok := m.hitTest(msg)
		if !ok || (pressSeen && pressedZone != t.zone) {
			return m, nil
		}

		return m.do(t.act)
	default:
		return m, nil
	}
}

// hitTest finds the current screen's zone under msg. Only zones of the current
// screen are checked, so a stale zone from the previous screen can never fire.
func (m *Model) hitTest(msg tea.MouseMsg) (target, bool) {
	for _, b := range m.buttons() {
		if m.zones.Get(zoneButton + b.id).InBounds(msg) {
			return target{zone: zoneButton + b.id, act: b.act}, true
		}
	}

	switch m.state {
	case stateAddEdit:
		switch {
		case m.zones.Get(zoneFieldFront).InBounds(msg):
			return target{zone: zoneFieldFront, act: actFocusFront}, true
		case m.zones.Get(zoneFieldBack).InBounds(msg):
			return target{zone: zoneFieldBack, act: actFocusBack}, true
		}
	default:
	}

	return target{}, false
}
