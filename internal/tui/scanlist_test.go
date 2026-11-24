package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"anki/internal/deckbuilder"
	"anki/internal/deckbuilder/usecase/usecasetest"
)

func makeSuggestions(n int) []deckbuilder.Suggestion {
	out := make([]deckbuilder.Suggestion, n)
	for i := range out {
		out[i] = deckbuilder.Suggestion{NoteID: uint64(i + 1), Lemma: fmt.Sprintf("w%02d", i), Preview: "p"}
	}

	return out
}

// scanScreen returns a sized model on the suggestion list.
func scanScreen(t *testing.T, w, h int, s []deckbuilder.Suggestion) *Model {
	t.Helper()

	m := New(usecasetest.FakeService{
		ApplyFunc: func(_ context.Context, s []deckbuilder.Suggestion) (int, int, error) {
			return len(s), 0, nil
		},
	}, "Deutsch")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: w, Height: h})
	m, _ = update(t, m, scanDoneMsg{suggestions: s})

	return m
}

func TestScanWindowKeepsCursorVisible(t *testing.T) {
	m := scanScreen(t, 80, 15, makeSuggestions(30))

	if h := lipgloss.Height(m.render()); h > 15 {
		t.Fatalf("scan screen is %d rows, want <= 15", h)
	}

	for range 20 {
		m, _ = update(t, m, runes("j"))
	}

	win := m.scanWindow()
	if m.cursor != 20 || m.cursor < m.scanOffset || m.cursor >= m.scanOffset+win {
		t.Fatalf("cursor=%d offset=%d window=%d: cursor not visible", m.cursor, m.scanOffset, win)
	}

	out := m.View()
	if !strings.Contains(out, "w20") || strings.Contains(out, "w00") {
		t.Fatalf("window should show w20 and hide w00:\n%s", out)
	}
}

func TestScanNextPageMovesWindow(t *testing.T) {
	m := scanScreen(t, 80, 15, makeSuggestions(30))

	if got := buttonIDs(m.buttons()); !slices.Equal(got, []string{"prev-page", "next-page", "apply", "back"}) {
		t.Fatalf("buttons = %v, want prev-page, next-page, apply, back", got)
	}

	m, _ = tap(t, m, "btn-next-page")
	if m.cursor != m.scanWindow() || m.scanOffset != m.scanWindow() {
		t.Fatalf("cursor=%d offset=%d, want both %d", m.cursor, m.scanOffset, m.scanWindow())
	}
}

func TestScanPageButtonsHiddenWhenAllFit(t *testing.T) {
	m := scanScreen(t, 80, 30, makeSuggestions(3))

	if got := buttonIDs(m.buttons()); !slices.Equal(got, []string{"apply", "back"}) {
		t.Fatalf("buttons = %v, want apply, back", got)
	}
}

func TestTapScanRowTogglesSelection(t *testing.T) {
	s := makeSuggestions(3)
	s[2].Skipped = true
	s[2].Reason = "not found"
	m := scanScreen(t, 80, 30, s)

	m, _ = tap(t, m, "scan-row-1")
	if m.cursor != 1 || m.selected[1] {
		t.Fatalf("cursor=%d selected[1]=%v, want cursor 1 and row deselected", m.cursor, m.selected[1])
	}

	m, _ = tap(t, m, "scan-row-2")
	if m.cursor != 2 || m.selected[2] {
		t.Fatalf("cursor=%d selected[2]=%v, want cursor 2 and skipped row unselected", m.cursor, m.selected[2])
	}
}

func TestWheelMovesScanCursor(t *testing.T) {
	m := scanScreen(t, 80, 30, makeSuggestions(3))

	m, _ = update(t, m, tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, want 1 after wheel down", m.cursor)
	}
}

func TestTapApplyThenMenu(t *testing.T) {
	m := scanScreen(t, 80, 30, makeSuggestions(3))

	m, cmd := tap(t, m, "btn-apply")
	if m.state != stateApplyLoading || cmd == nil {
		t.Fatalf("state = %d, want stateApplyLoading with a command", m.state)
	}

	m, _ = update(t, m, applyDoneMsg{updated: 3})

	m, _ = tap(t, m, "btn-menu")
	if m.state != stateModePick {
		t.Fatalf("state = %d, want stateModePick", m.state)
	}
}

func TestScanRowsTappableAcrossWidth(t *testing.T) {
	m := scanScreen(t, 80, 30, makeSuggestions(3))

	zoneCenter(t, m, "scan-row-0")

	if end := m.zones.Get("scan-row-0").EndX; end < 70 {
		t.Fatalf("scan-row-0 EndX = %d, want >= 70", end)
	}
}

func TestLongScanRowStaysOneLine(t *testing.T) {
	s := makeSuggestions(3)
	s[0].Preview = strings.Repeat("lang ", 20)
	s[1].Preview = "erste Zeile\nzweite Zeile"
	m := scanScreen(t, 40, 30, s)

	// title + blank + 3 rows + blank + footer
	want := 2 + 3 + 1 + lipgloss.Height(m.renderButtons(m.buttons()))
	if h := lipgloss.Height(m.render()); h != want {
		t.Fatalf("scan screen is %d rows, want %d (one line per suggestion):\n%s", h, want, m.render())
	}

	_, _ = zoneCenter(t, m, "scan-row-0")
	if z := m.zones.Get("scan-row-0"); z.StartY != z.EndY {
		t.Fatalf("scan-row-0 spans rows %d..%d, want a single row", z.StartY, z.EndY)
	}
}

func TestScanGrowingWindowResetsOffset(t *testing.T) {
	m := scanScreen(t, 80, 15, makeSuggestions(30))
	for range 29 {
		m, _ = update(t, m, runes("j"))
	}

	m, _ = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 60})
	if m.scanOffset != 0 || !strings.Contains(m.render(), "w00") {
		t.Fatalf("offset=%d, want 0 with w00 visible:\n%s", m.scanOffset, m.render())
	}
}

func TestScanPagingMovesWholeWindow(t *testing.T) {
	m := scanScreen(t, 80, 15, makeSuggestions(30))
	if m.scanWindow() != 9 {
		t.Fatalf("window = %d, want 9", m.scanWindow())
	}

	m.do(actNextPage)

	if m.scanOffset != 9 || m.cursor != 9 {
		t.Fatalf("after Next offset=%d cursor=%d, want 9 and 9", m.scanOffset, m.cursor)
	}

	m = scanScreen(t, 80, 15, makeSuggestions(30))
	for range 29 {
		m, _ = update(t, m, runes("j"))
	}

	m.do(actPrevPage)

	if m.scanOffset != 12 || m.cursor < 12 || m.cursor >= 21 {
		t.Fatalf("after Prev offset=%d cursor=%d, want 12 and cursor in [12,21)", m.scanOffset, m.cursor)
	}
}

func TestScanEmptyListZeroHeightOffset(t *testing.T) {
	m := scanScreen(t, 80, 15, nil)
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 0})
	m.clampScanOffset()

	if m.scanOffset != 0 {
		t.Fatalf("offset = %d, want 0", m.scanOffset)
	}
}

func TestScanWindowIndependentOfSelectedCount(t *testing.T) {
	m := scanScreen(t, 28, 20, makeSuggestions(10))
	win := m.scanWindow()

	m.do(actToggle)

	if got := m.scanWindow(); got != win {
		t.Fatalf("window %d -> %d after deselecting a row", win, got)
	}

	m.do(actToggle)

	if got := m.scanWindow(); got != win {
		t.Fatalf("window %d -> %d after reselecting a row", win, got)
	}
}

func TestTabInScanPreviewStaysOneLine(t *testing.T) {
	s := makeSuggestions(3)
	s[0].Preview = strings.Repeat("a\t", 30)
	m := scanScreen(t, 40, 30, s)

	want := 2 + 3 + 1 + lipgloss.Height(m.renderButtons(m.buttons()))
	if h := lipgloss.Height(m.render()); h != want {
		t.Fatalf("scan screen is %d rows, want %d:\n%s", h, want, m.render())
	}
}
