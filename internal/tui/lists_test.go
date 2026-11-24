package tui

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"anki/internal/deckbuilder"
	"anki/internal/deckbuilder/usecase/usecasetest"
	"anki/internal/flashcard"
)

// deckScreen returns a sized model on the deck picker with n decks D00..Dnn.
func deckScreen(t *testing.T, w, h, n int) *Model {
	t.Helper()

	decks := make([]flashcard.DeckName, n)
	for i := range decks {
		decks[i] = flashcard.DeckName(fmt.Sprintf("D%02d", i))
	}

	m := New(usecasetest.FakeService{}, "")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: w, Height: h})
	m, _ = update(t, m, decksMsg{decks: decks})

	return m
}

func TestTapDeckRowOpensModePick(t *testing.T) {
	m := deckScreen(t, 80, 30, 3)

	m, _ = tap(t, m, "deck-row-1")
	if m.state != stateModePick || m.deck != "D01" {
		t.Fatalf("state=%d deck=%q, want mode pick for D01", m.state, m.deck)
	}
}

func TestTapModeRowStartsScan(t *testing.T) {
	m := New(usecasetest.FakeService{
		ScanDeckFunc: func(_ context.Context, _ flashcard.DeckName) ([]deckbuilder.Suggestion, error) {
			return nil, nil
		},
	}, "Deutsch")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 30})

	m, cmd := tap(t, m, "mode-row-1")
	if m.state != stateScanLoading || cmd == nil {
		t.Fatalf("state = %d, want stateScanLoading with a command", m.state)
	}
}

func TestTapModeBackAndQuit(t *testing.T) {
	m := deckScreen(t, 80, 30, 2)
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	m, _ = tap(t, m, "btn-back")
	if m.state != stateDeckPick {
		t.Fatalf("state = %d, want stateDeckPick after Back", m.state)
	}

	_, cmd := tap(t, m, "btn-quit")
	if cmd == nil {
		t.Fatalf("Quit should return a command")
	}

	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("Quit command returned %T, want tea.QuitMsg", cmd())
	}
}

func TestDeckPageButtonsOnlyWithManyPages(t *testing.T) {
	m := deckScreen(t, 80, 14, 1)
	if slices.Contains(buttonIDs(m.buttons()), "next-page") {
		t.Fatalf("single page must not show page buttons: %v", buttonIDs(m.buttons()))
	}

	m = deckScreen(t, 80, 14, 20)
	if got := buttonIDs(m.buttons()); !slices.Equal(got, []string{"prev-page", "next-page", "quit"}) {
		t.Fatalf("buttons = %v, want prev-page, next-page, quit", got)
	}

	m, _ = tap(t, m, "btn-next-page")
	if m.deckList.Paginator.Page != 1 {
		t.Fatalf("page = %d, want 1 after Next", m.deckList.Paginator.Page)
	}
}

func TestWheelMovesDeckCursor(t *testing.T) {
	m := deckScreen(t, 80, 30, 3)

	m, _ = update(t, m, tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if m.deckList.Index() != 1 {
		t.Fatalf("index = %d, want 1 after wheel down", m.deckList.Index())
	}

	m, _ = update(t, m, tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress})
	if m.deckList.Index() != 0 {
		t.Fatalf("index = %d, want 0 after wheel up", m.deckList.Index())
	}
}

func TestDeckListLeavesRoomForButtons(t *testing.T) {
	m := deckScreen(t, 80, 20, 20)

	if h := lipgloss.Height(m.render()); h > 20 {
		t.Fatalf("deck screen is %d rows, want <= 20", h)
	}
}

func TestDeckListFitsNarrowWindow(t *testing.T) {
	m := deckScreen(t, 40, 16, 20)

	if h := lipgloss.Height(m.render()); h > 16 {
		t.Fatalf("deck screen at 40x16 is %d rows, want <= 16", h)
	}
}

func TestTapLongDeckTitleBeyondDescription(t *testing.T) {
	m := New(usecasetest.FakeService{}, "")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 30})
	m, _ = update(t, m, decksMsg{decks: []flashcard.DeckName{"A", "Sehr langer Deckname hier"}})

	zoneCenter(t, m, "deck-row-1")
	z := m.zones.Get("deck-row-1")
	x, y := z.StartX+2+20, z.StartY

	m, _ = update(t, m, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m, _ = update(t, m, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft})

	if m.state != stateModePick || m.deck != "Sehr langer Deckname hier" {
		t.Fatalf("state=%d deck=%q, want mode pick for the long deck", m.state, m.deck)
	}
}

func TestDeckListGetsTallerThanModeListWhenNarrow(t *testing.T) {
	m := deckScreen(t, 40, 16, 20)

	if m.deckList.Height() <= m.modeList.Height() {
		t.Fatalf("deck list height %d, mode list height %d; want deck > mode", m.deckList.Height(), m.modeList.Height())
	}
}

func TestModePagesByTouchOnShortWindow(t *testing.T) {
	m := New(usecasetest.FakeService{}, "Deutsch")

	m, _ = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 10})
	if m.modeList.Paginator.TotalPages <= 1 {
		t.Fatalf("precondition: mode list pages = %d, want > 1", m.modeList.Paginator.TotalPages)
	}

	got := buttonIDs(m.buttons())
	if !slices.Contains(got, "prev-page") || !slices.Contains(got, "next-page") {
		t.Fatalf("buttons = %v, want prev-page and next-page", got)
	}

	m, _ = tap(t, m, "btn-next-page")
	if m.modeList.Paginator.Page != 1 {
		t.Fatalf("page = %d, want 1 after Next", m.modeList.Paginator.Page)
	}
}

func TestTapDeckRowOnLaterPage(t *testing.T) {
	m := deckScreen(t, 80, 14, 20)

	m, _ = tap(t, m, "btn-next-page")

	per := m.deckList.Paginator.PerPage

	m, _ = tap(t, m, fmt.Sprintf("deck-row-%d", per))
	if want := fmt.Sprintf("D%02d", per); string(m.deck) != want {
		t.Fatalf("deck = %q, want %q", m.deck, want)
	}
}

func TestDeckFilterDisabled(t *testing.T) {
	m := deckScreen(t, 80, 30, 3)

	m, _ = update(t, m, runes("/"))
	if m.deckList.FilterState() != list.Unfiltered || m.state != stateDeckPick {
		t.Fatalf("filter state=%v state=%d, want Unfiltered on deck pick", m.deckList.FilterState(), m.state)
	}
}
