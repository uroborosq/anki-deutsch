package tui

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	zone "github.com/lrstanley/bubblezone"
)

// Zone prefixes of list rows; the suffix is the row's index in VisibleItems.
const (
	zoneDeckRow = "deck-row-"
	zoneModeRow = "mode-row-"
)

var (
	btnPrevPage = button{id: "prev-page", label: "◀ Prev", act: actPrevPage}
	btnNextPage = button{id: "next-page", label: "Next ▶", act: actNextPage}
)

// zoneDelegate wraps the default list delegate and marks every rendered row as
// a tappable zone prefix+index.
type zoneDelegate struct {
	list.DefaultDelegate

	zones  *zone.Manager
	prefix string
}

func (d zoneDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	var b strings.Builder

	d.DefaultDelegate.Render(&b, m, index, item)
	// Pad to the list width: a multi-line zone is the rectangle ending at the
	// last line's end, so the short description would shrink the tappable area.
	row := lipgloss.NewStyle().Width(m.Width()).Render(b.String())
	_, _ = fmt.Fprint(w, d.zones.Mark(d.prefix+strconv.Itoa(index), row))
}

// pageButtons returns the Prev/Next buttons when the content spans pages.
func pageButtons(paged bool) []button {
	if !paged {
		return nil
	}

	return []button{btnPrevPage, btnNextPage}
}

// tappedRow returns the index of the row zone prefix+i, for i in [start, end),
// hit by msg. Callers pass only the visible rows so a stale zone of a hidden
// row can never fire.
func (m *Model) tappedRow(msg tea.MouseMsg, prefix string, start, end int) (int, bool) {
	for i := start; i < end; i++ {
		if m.zones.Get(prefix + strconv.Itoa(i)).InBounds(msg) {
			return i, true
		}
	}

	return 0, false
}

// scroll moves the cursor of the active list one row per wheel step.
func (m *Model) scroll(delta int) (tea.Model, tea.Cmd) {
	switch m.state {
	case stateDeckPick:
		moveListCursor(&m.deckList, delta)
	case stateModePick:
		moveListCursor(&m.modeList, delta)
	case stateScanList:
		m.moveScanCursor(delta)
	case stateAddVariants:
		m.moveVariantCursor(delta)
	default:
	}

	return m, nil
}

func moveListCursor(l *list.Model, delta int) {
	if delta < 0 {
		l.CursorUp()
	} else {
		l.CursorDown()
	}
}

// page flips the active list one page back (dir < 0) or forward.
func (m *Model) page(dir int) {
	var l *list.Model

	switch m.state {
	case stateDeckPick:
		l = &m.deckList
	case stateModePick:
		l = &m.modeList
	case stateScanList:
		n := len(m.suggestions)
		if n == 0 {
			return
		}

		win := m.scanWindow()
		m.scanOffset = min(max(m.scanOffset+dir*win, 0), max(n-win, 0))
		m.cursor = min(max(m.cursor+dir*win, 0), n-1)
		m.clampScanOffset()

		return
	default:
		return
	}

	if dir < 0 {
		l.PrevPage()
	} else {
		l.NextPage()
	}
}

// visibleBounds is the range of VisibleItems indices on the list's current page.
func visibleBounds(l *list.Model) (int, int) {
	return l.Paginator.GetSliceBounds(len(l.VisibleItems()))
}
