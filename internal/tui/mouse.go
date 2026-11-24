package tui

import (
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
)

// Zones of the editor fields; a tap focuses the field.
const (
	zoneFieldFront = "field-front"
	zoneFieldBack  = "field-back"
)

// target is what a tap at a cell activates: the zone it hit and the action.
type target struct {
	zone   string
	act    action
	before func() // optional; runs before act (e.g. select the tapped row)
}

// handleMouse routes a mouse event. A tap is a left press followed by a release
// (left, or none for X10 encoding) in the same zone; a release that lands in a
// different zone than its press is ignored, so a finger slipping from one
// control onto another fires nothing. A release with no preceding press is
// accepted, for terminals that report only releases. Other buttons and motion
// are ignored. The wheel (any action) scrolls the active list and never touches
// the press state.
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

		if t.before != nil {
			t.before()
		}

		return m.do(t.act)
	case msg.Button == tea.MouseButtonWheelUp:
		return m.scroll(-1)
	case msg.Button == tea.MouseButtonWheelDown:
		return m.scroll(1)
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
	case stateDeckPick:
		start, end := visibleBounds(&m.deckList)
		if i, ok := m.tappedRow(msg, zoneDeckRow, start, end); ok {
			return target{zone: zoneDeckRow + strconv.Itoa(i), act: actSelect, before: func() { m.deckList.Select(i) }}, true
		}
	case stateModePick:
		start, end := visibleBounds(&m.modeList)
		if i, ok := m.tappedRow(msg, zoneModeRow, start, end); ok {
			return target{zone: zoneModeRow + strconv.Itoa(i), act: actSelect, before: func() { m.modeList.Select(i) }}, true
		}
	case stateScanList:
		end := min(m.scanOffset+m.scanWindow(), len(m.suggestions))
		if i, ok := m.tappedRow(msg, zoneScanRow, m.scanOffset, end); ok {
			return target{zone: zoneScanRow + strconv.Itoa(i), act: actToggle, before: func() { m.cursor = i; m.clampScanOffset() }}, true
		}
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
