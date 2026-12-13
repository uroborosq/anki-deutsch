package tui

import (
	"fmt"
	"slices"

	"github.com/charmbracelet/lipgloss"

	"anki/internal/deckbuilder"
)

// zoneScanRow prefixes the zone of each suggestion row; the suffix is its index.
const zoneScanRow = "scan-row-"

// scanChrome counts the rows of the suggestion screen besides the rows and the
// footer: the title, the blank line after it and the blank line before the footer.
const scanChrome = 3

// btnVariant switches the suggestion under the cursor to its next variant; it
// is shown only when that suggestion is ambiguous.
var btnVariant = button{id: "variant", label: "Variant", key: "v", act: actVariant}

// scanFooterButtons is the tallest footer the suggestion list can show; the row
// window is sized against it so it never depends on the buttons it decides.
func (m *Model) scanFooterButtons() []button {
	// The Apply label is sized for the largest possible count so the footer
	// height never changes as rows are toggled.
	apply := button{id: "apply", label: fmt.Sprintf("Apply (%d)", len(m.suggestions)), key: "a", act: actApply}

	bs := []button{btnPrevPage, btnNextPage, apply}
	if slices.ContainsFunc(m.suggestions, deckbuilder.Suggestion.Ambiguous) {
		bs = append(bs, btnVariant)
	}

	return append(bs, btnBack)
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
	if win <= 0 || len(m.suggestions) == 0 {
		m.scanOffset = 0

		return
	}

	if m.cursor < m.scanOffset {
		m.scanOffset = m.cursor
	}

	if m.cursor >= m.scanOffset+win {
		m.scanOffset = m.cursor - win + 1
	}

	m.scanOffset = max(min(m.scanOffset, len(m.suggestions)-win), 0)
}

// notFilled counts the suggestions the summary reports as skipped: those the
// dictionary could not fill (Skipped, e.g. not found) and the ambiguous ones
// left unchecked. An unchecked unambiguous row is the user's choice and is not
// counted. This is the same rule as the Android app.
func (m *Model) notFilled() int {
	n := 0

	for i, s := range m.suggestions {
		if s.Skipped || (s.Ambiguous() && !m.selected[i]) {
			n++
		}
	}

	return n
}
