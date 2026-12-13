package tui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// zoneCompletionRow prefixes the zone of each completion row; the suffix is its
// index.
const zoneCompletionRow = "completion-row-"

// noHighlight marks that no completion row is highlighted.
const noHighlight = -1

// inputChrome counts the rows of the input screen besides the completion rows
// and the footer: the title, the deck line, a blank line, the 3-row input box
// and the blank line before the footer.
const inputChrome = 7

// compWindow is how many completion rows are shown: those that fit between the
// input box and the footer, so the block never pushes the input off a low
// window. Before the first WindowSizeMsg every row is shown. Highlight, enter
// and taps work on these rows only.
func (m *Model) compWindow() int {
	if m.height <= 0 {
		return len(m.completions)
	}

	footer := lipgloss.Height(m.renderButtons(inputButtons()))

	return clamp(m.height-inputChrome-footer, 0, len(m.completions))
}

// clampHighlight drops a highlight on a row that is no longer shown.
func (m *Model) clampHighlight() {
	if m.compHighlight >= m.compWindow() {
		m.compHighlight = noHighlight
	}
}

// inputChanged reacts to a change of the typed text: the highlight is cleared
// and completions for the new text are requested. The old rows stay until the
// answer arrives.
func (m *Model) inputChanged() tea.Cmd {
	m.compHighlight = noHighlight
	return completeCmd(m.svc, m.input.Value())
}

// clearCompletions hides the completion block.
func (m *Model) clearCompletions() {
	m.completions = nil
	m.compHighlight = noHighlight
}

// applyCompletions shows the completions of msg, unless the input screen has
// been left or the text has changed since they were requested.
func (m *Model) applyCompletions(msg completeMsg) {
	if m.state != stateAddInput || msg.text != m.input.Value() {
		return
	}

	m.completions = msg.items
	m.compHighlight = noHighlight
}

// moveHighlight moves the completion highlight by delta. Down from no highlight
// selects the first row, up from the first row clears it; it never wraps.
func (m *Model) moveHighlight(delta int) {
	if m.compWindow() == 0 {
		return
	}

	m.compHighlight = clamp(m.compHighlight+delta, noHighlight, m.compWindow()-1)
}

// takeHighlighted puts the highlighted completion's Text (the typed article or
// "sich", then the lemma) into the input, so the lookup that follows searches
// it.
func (m *Model) takeHighlighted() {
	if m.compHighlight < 0 || m.compHighlight >= m.compWindow() {
		return
	}

	m.input.SetValue(m.completions[m.compHighlight].Text)
	m.input.CursorEnd()
}

// viewCompletions renders one row per shown completion, lemma column then
// gloss, each ending with a newline; nothing when none is shown.
func (m *Model) viewCompletions() string {
	shown := m.completions[:m.compWindow()]
	if len(shown) == 0 {
		return ""
	}

	lemmaW := 0
	for _, c := range shown {
		lemmaW = max(lemmaW, lipgloss.Width(c.Lemma))
	}

	var b strings.Builder

	for i, c := range shown {
		cursor := "  "
		if i == m.compHighlight {
			cursor = m.styles.Selected.Render("▌ ")
		}

		lemma := c.Lemma + strings.Repeat(" ", lemmaW-lipgloss.Width(c.Lemma))
		row := cursor + m.styles.Item.Render(lemma) + "  " +
			m.styles.Faint.Render(flattenReplacer.Replace(c.Gloss))

		b.WriteString(m.zones.Mark(zoneCompletionRow+strconv.Itoa(i), m.fitRow(row)))
		b.WriteString("\n")
	}

	return b.String()
}

// fitRow truncates a one-line row to the window width and pads it to the full
// width, so the whole line is tappable. Before the first WindowSizeMsg the row
// is left as is.
func (m *Model) fitRow(row string) string {
	if m.width <= 0 {
		return row
	}

	row = ansi.Truncate(row, m.width, "…")

	return lipgloss.NewStyle().Width(m.width).Render(row)
}
