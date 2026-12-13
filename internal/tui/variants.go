package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"anki/internal/deckbuilder"
	"anki/internal/flashcard"
)

// zoneVariantRow prefixes the zone of each variant row; the suffix is its index.
const zoneVariantRow = "variant-row-"

// showVariants opens the variants screen, each row checked as preselected.
func (m *Model) showVariants(variants []deckbuilder.Variant) {
	m.variants = variants
	m.variantChecked = make([]bool, len(variants))

	for i, v := range variants {
		m.variantChecked[i] = v.Preselected
	}

	m.variantCursor = 0
	m.state = stateAddVariants
}

// checkedNotes returns the checked variants' notes in list order.
func (m *Model) checkedNotes() []flashcard.Note {
	notes := make([]flashcard.Note, 0, len(m.variants))
	for i, v := range m.variants {
		if m.variantChecked[i] {
			notes = append(notes, v.Note)
		}
	}

	return notes
}

// addChecked adds the checked variants one after another; nothing happens when
// none is checked.
func (m *Model) addChecked() (tea.Model, tea.Cmd) {
	notes := m.checkedNotes()
	if len(notes) == 0 {
		return m, nil
	}

	m.state = stateAddSaving

	return m, tea.Batch(m.spinner.Tick, addBatchCmd(m.svc, m.deck, notes))
}

// moveVariantCursor moves the variant cursor by delta, clamped to the list.
func (m *Model) moveVariantCursor(delta int) {
	if len(m.variants) == 0 {
		return
	}

	m.variantCursor = clamp(m.variantCursor+delta, 0, len(m.variants)-1)
}

// addButtonVariants shows how many variants will be added.
func (m *Model) addButtonVariants() button {
	label := fmt.Sprintf("Add (%d)", len(m.checkedNotes()))
	return button{id: "add", label: label, key: "⏎", act: actAdd}
}

// batchAdded counts the notes of the last batch that were added.
func (m *Model) batchAdded() int {
	n := 0

	for _, r := range m.batch {
		if r.err == nil {
			n++
		}
	}

	return n
}

// viewAddVariants renders one checkable row per variant of the looked-up word.
func (m *Model) viewAddVariants() string {
	var b strings.Builder
	b.WriteString(m.styles.Title.Render(fmt.Sprintf(" %s — %d variants ", m.lastLemma, len(m.variants))))
	b.WriteString("\n")
	b.WriteString(m.styles.Faint.Render("deck: " + string(m.deck)))
	b.WriteString("\n\n")

	labels := make([]string, len(m.variants))
	labelW := 0

	for i, v := range m.variants {
		labels[i] = v.Note.Front
		if v.ProperName {
			labels[i] += " (name)"
		}

		labelW = max(labelW, lipgloss.Width(labels[i]))
	}

	for i, v := range m.variants {
		cursor := "  "
		if i == m.variantCursor {
			cursor = m.styles.Selected.Render("▌ ")
		}

		box := "[ ]"
		if m.variantChecked[i] {
			box = m.styles.Checkbox.Render("[x]")
		}

		label := labels[i] + strings.Repeat(" ", labelW-lipgloss.Width(labels[i]))
		back, _, _ := strings.Cut(v.Note.Back, "\n")
		row := fmt.Sprintf("%s%s %s  %s", cursor, box,
			m.styles.Gender(firstArticle(v.Note.Front)).Render(label),
			m.styles.Item.Render(flattenReplacer.Replace(back)))

		b.WriteString(m.zones.Mark(zoneVariantRow+strconv.Itoa(i), m.fitRow(row)))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(m.renderButtons(m.buttons()))

	return b.String()
}

// viewBatchResult renders the outcome of a multi-variant add: how many cards
// were added and, for each failed one, its front and the error.
func (m *Model) viewBatchResult() string {
	added := m.batchAdded()
	summary := fmt.Sprintf("Added %d of %d", added, len(m.batch))

	var b strings.Builder

	switch added {
	case len(m.batch):
		b.WriteString(m.styles.OK.Render("✓ " + summary))
	case 0:
		b.WriteString(m.styles.Err.Render("✗ " + summary))
	default:
		b.WriteString(m.styles.Warn.Render(summary))
	}

	for _, r := range m.batch {
		if r.err != nil {
			b.WriteString("\n")
			b.WriteString(m.styles.Err.Render("✗ " + r.front + ": " + r.err.Error()))
		}
	}

	return b.String()
}
