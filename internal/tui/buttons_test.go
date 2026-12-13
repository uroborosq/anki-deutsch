package tui

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"anki/internal/deckbuilder/usecase/usecasetest"
	"anki/internal/flashcard"
)

func TestButtonsPerState(t *testing.T) {
	tests := []struct {
		name        string
		defaultDeck string
		st          state
		want        []string
	}{
		{"deck pick", "", stateDeckPick, []string{"quit"}},
		{"mode pick", "", stateModePick, []string{"back", "quit"}},
		{"mode pick with flag deck", "Deutsch", stateModePick, []string{"quit"}},
		{"input", "Deutsch", stateAddInput, []string{"lookup", "manual", "clear", "back"}},
		{"preview", "Deutsch", stateAddPreview, []string{"add", "edit", "cancel"}},
		{"variants", "Deutsch", stateAddVariants, []string{"add", "edit", "cancel"}},
		{"edit", "Deutsch", stateAddEdit, []string{"save", "cancel"}},
		{"result", "Deutsch", stateAddResult, []string{"next"}},
		{"scan list", "Deutsch", stateScanList, []string{"apply", "back"}},
		{"summary", "Deutsch", stateScanSummary, []string{"menu"}},
		{"loading", "Deutsch", stateAddLoading, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New(usecasetest.FakeService{}, tt.defaultDeck)
			m.state = tt.st

			if got := buttonIDs(m.buttons()); !slices.Equal(got, tt.want) {
				t.Fatalf("buttons = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestButtonsWrapOnNarrowWidth(t *testing.T) {
	m := New(usecasetest.FakeService{}, "Deutsch")
	m.state = stateAddInput

	m.setSize(120, 30)

	if h := lipgloss.Height(m.renderButtons(m.buttons())); h != 3 {
		t.Fatalf("wide footer height = %d, want 3 (one row)", h)
	}

	m.setSize(40, 30)

	footer := m.renderButtons(m.buttons())
	if h := lipgloss.Height(footer); h != 6 {
		t.Fatalf("narrow footer height = %d, want 6 (two rows)", h)
	}

	if w := lipgloss.Width(footer); w > 40 {
		t.Fatalf("narrow footer width = %d, want <= 40", w)
	}
}

func TestViewRecordsButtonZonesAndStripsMarkers(t *testing.T) {
	m := New(usecasetest.FakeService{}, "Deutsch")
	m.setSize(100, 30)
	m.state = stateAddInput

	out := m.View()
	if regexp.MustCompile(`\x1b\[\d+z`).MatchString(out) {
		t.Fatalf("View output still contains zone markers: %q", out)
	}

	for _, label := range []string{"Lookup", "Manual", "Clear", "Back"} {
		if !strings.Contains(out, label) {
			t.Fatalf("View missing button %q:\n%s", label, out)
		}
	}

	if _, y := zoneCenter(t, m, "btn-lookup"); y < 4 {
		t.Fatalf("btn-lookup at row %d, want below the title and input", y)
	}
}

func TestDeckPickIgnoresPagesBeforeSizing(t *testing.T) {
	m := New(usecasetest.FakeService{}, "")

	decks := make([]flashcard.DeckName, 20)
	for i := range decks {
		decks[i] = flashcard.DeckName(fmt.Sprintf("D%d", i))
	}

	m, _ = update(t, m, decksMsg{decks: decks})

	if got := buttonIDs(m.buttons()); !slices.Equal(got, []string{"quit"}) {
		t.Fatalf("buttons = %v, want [quit]", got)
	}
}
