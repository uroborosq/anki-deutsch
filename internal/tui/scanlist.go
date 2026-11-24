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
