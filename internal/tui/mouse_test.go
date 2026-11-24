package tui

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"anki/internal/deckbuilder/usecase/usecasetest"
	"anki/internal/flashcard"
)

// inputScreen returns a sized model on the word-input screen.
func inputScreen(t *testing.T, svc usecasetest.FakeService) *Model {
	t.Helper()

	m := New(svc, "Deutsch")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if m.state != stateAddInput {
		t.Fatalf("state = %d, want stateAddInput", m.state)
	}

	return m
}

func TestTapLookupStartsPreview(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{
		PreviewWordFunc: func(_ context.Context, _ string) (flashcard.Note, error) {
			return flashcard.Note{Front: "der Hund"}, nil
		},
	})
	m.input.SetValue("Hund")

	m, cmd := tap(t, m, "btn-lookup")
	if m.state != stateAddLoading || cmd == nil {
		t.Fatalf("state = %d (cmd nil: %v), want stateAddLoading with a command", m.state, cmd == nil)
	}
}

func TestTapManualThenSave(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Quark")

	m, _ = tap(t, m, "btn-manual")
	if m.state != stateAddEdit || m.editFocus != 1 {
		t.Fatalf("state=%d focus=%d, want editor with Back focused", m.state, m.editFocus)
	}

	m.editBack.SetValue("творог")

	m, _ = tap(t, m, "btn-save")
	if m.state != stateAddPreview || m.previewNote.Back != "творог" {
		t.Fatalf("state=%d Back=%q, want preview with the edited Back", m.state, m.previewNote.Back)
	}
}

func TestTapEditorFieldsSwitchFocus(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Quark")
	m.do(actManual)

	m, _ = tap(t, m, "field-front")
	if m.editFocus != 0 {
		t.Fatalf("focus = %d after tapping Front, want 0", m.editFocus)
	}

	m, _ = tap(t, m, "field-back")
	if m.editFocus != 1 {
		t.Fatalf("focus = %d after tapping Back, want 1", m.editFocus)
	}
}

func TestTapPreviewAdd(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m, _ = update(t, m, previewDoneMsg{note: flashcard.Note{Front: "der Hund", Back: "собака"}})

	m, cmd := tap(t, m, "btn-add")
	if m.state != stateAddSaving || cmd == nil {
		t.Fatalf("state = %d, want stateAddSaving with a command", m.state)
	}
}

func TestTapResultNextWord(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m, _ = update(t, m, addDoneMsg{id: 7})

	m, _ = tap(t, m, "btn-next")
	if m.state != stateAddInput {
		t.Fatalf("state = %d, want stateAddInput", m.state)
	}
}

func TestTapOutsideZonesIsNoop(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	_ = m.View()

	m, _ = update(t, m, tea.MouseMsg{X: 0, Y: 0, Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft})
	if m.state != stateAddInput {
		t.Fatalf("state = %d, want stateAddInput after a tap on the title", m.state)
	}
}

func TestPressWithoutReleaseIsNoop(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Hund")

	x, y := zoneCenter(t, m, "btn-lookup")

	m, _ = update(t, m, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.state != stateAddInput {
		t.Fatalf("state = %d, want stateAddInput: only a release counts as a tap", m.state)
	}
}

func TestClipToHeightKeepsBottomLines(t *testing.T) {
	if got := clipToHeight("a\nb\nc\nd", 2); got != "c\nd" {
		t.Fatalf("clipToHeight = %q, want %q", got, "c\nd")
	}

	if got := clipToHeight("a\nb", 5); got != "a\nb" {
		t.Fatalf("short view changed: %q", got)
	}

	if got := clipToHeight("a\nb", 0); got != "a\nb" {
		t.Fatalf("zero height must not clip: %q", got)
	}
}

// The editor is taller than a 12-row window (its textarea is 6 rows); the
// renderer drops the top rows, and taps must still hit the buttons.
func TestTapSaveOnOverflowingEditor(t *testing.T) {
	m := New(usecasetest.FakeService{}, "Deutsch")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 40, Height: 12})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m.input.SetValue("Quark")
	m.do(actManual)

	if h := lipgloss.Height(m.render()); h <= 12 {
		t.Fatalf("precondition: editor should overflow 12 rows, got %d", h)
	}

	if h := lipgloss.Height(m.View()); h > 12 {
		t.Fatalf("View height = %d, want <= 12", h)
	}

	m, _ = tap(t, m, "btn-save")
	if m.state != stateAddPreview {
		t.Fatalf("state = %d, want stateAddPreview after tapping Save", m.state)
	}
}
