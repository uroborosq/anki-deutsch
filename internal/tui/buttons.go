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
		return append(pageButtons(m.deckList.Paginator.TotalPages > 1), btnQuit)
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
	return []button{btnPrevPage, btnNextPage, btnBack, btnQuit}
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
