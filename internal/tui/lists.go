package tui

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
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
	_, _ = fmt.Fprint(w, d.zones.Mark(d.prefix+strconv.Itoa(index), b.String()))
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
	switch m.state {
	case stateDeckPick:
		if dir < 0 {
			m.deckList.PrevPage()
		} else {
			m.deckList.NextPage()
		}
	default:
	}
}

// visibleBounds is the range of VisibleItems indices on the list's current page.
func visibleBounds(l *list.Model) (int, int) {
	return l.Paginator.GetSliceBounds(len(l.VisibleItems()))
}
