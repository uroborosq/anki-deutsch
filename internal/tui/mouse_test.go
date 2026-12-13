package tui

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"anki/internal/deckbuilder"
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
		PreviewWordFunc: func(_ context.Context, _ string) ([]deckbuilder.Variant, error) {
			return []deckbuilder.Variant{{Note: flashcard.Note{Front: "der Hund"}, Preselected: true}}, nil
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
	m, _ = update(t, m, oneVariant(flashcard.Note{Front: "der Hund", Back: "собака"}))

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
	m.input.SetValue("Hund")

	x, y := zoneCenter(t, m, "btn-lookup")

	// Layout: title 0, deck 1, blank 2, input box 3-5, blank 6, buttons 7-9.
	// Row y-2 is the blank line between the input box and the buttons.
	y -= 2
	if m.zones.Get("btn-lookup").InBounds(tea.MouseMsg{X: x, Y: y}) {
		t.Fatalf("precondition: (%d,%d) must be outside every zone", x, y)
	}

	m, _ = update(t, m, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m, _ = update(t, m, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft})

	if m.state != stateAddInput || m.input.Value() != "Hund" {
		t.Fatalf("state=%d value=%q, want untouched input screen", m.state, m.input.Value())
	}
}

func mouse(x, y int, a tea.MouseAction, b tea.MouseButton) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Action: a, Button: b}
}

func TestDragBetweenButtonsIsIgnored(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Hund")

	lx, ly := zoneCenter(t, m, "btn-lookup")
	cx, cy := zoneCenter(t, m, "btn-clear")

	m, _ = update(t, m, mouse(lx, ly, tea.MouseActionPress, tea.MouseButtonLeft))
	m, _ = update(t, m, mouse(cx, cy, tea.MouseActionRelease, tea.MouseButtonLeft))

	if m.state != stateAddInput || m.input.Value() != "Hund" {
		t.Fatalf("state=%d value=%q, want drag ignored", m.state, m.input.Value())
	}
}

func TestReleaseWithoutPressStillTaps(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Hund")

	x, y := zoneCenter(t, m, "btn-clear")

	m, _ = update(t, m, mouse(x, y, tea.MouseActionRelease, tea.MouseButtonLeft))
	if m.input.Value() != "" {
		t.Fatalf("value = %q, want cleared", m.input.Value())
	}
}

func TestX10ReleaseCounts(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Hund")

	x, y := zoneCenter(t, m, "btn-clear")

	m, _ = update(t, m, mouse(x, y, tea.MouseActionPress, tea.MouseButtonLeft))
	m, _ = update(t, m, mouse(x, y, tea.MouseActionRelease, tea.MouseButtonNone))

	if m.input.Value() != "" {
		t.Fatalf("value = %q, want cleared", m.input.Value())
	}
}

func TestRightButtonIgnored(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Hund")

	x, y := zoneCenter(t, m, "btn-clear")

	m, _ = update(t, m, mouse(x, y, tea.MouseActionPress, tea.MouseButtonRight))
	m, _ = update(t, m, mouse(x, y, tea.MouseActionRelease, tea.MouseButtonRight))

	if m.input.Value() != "Hund" {
		t.Fatalf("value = %q, want unchanged", m.input.Value())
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

// editorAt opens the manual editor on a width-80 window of height h.
func editorAt(t *testing.T, h int) *Model {
	t.Helper()

	m := New(usecasetest.FakeService{}, "Deutsch")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 80, Height: h})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m.input.SetValue("Quark")
	m.do(actManual)

	return m
}

func minEditorHeight(t *testing.T) int {
	t.Helper()

	m := New(usecasetest.FakeService{}, "Deutsch")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 30})
	m.state = stateAddEdit

	return editorChrome + 2 + lipgloss.Height(m.renderButtons(m.buttons()))
}

func TestEditorFitsEveryHeightFromMinimum(t *testing.T) {
	for h := minEditorHeight(t); h <= 24; h++ {
		m := editorAt(t, h)
		if got := lipgloss.Height(m.render()); got > h {
			t.Errorf("height %d: editor is %d rows tall", h, got)
		}
	}
}

func TestTapFrontAndSaveAtMinimumHeight(t *testing.T) {
	m := editorAt(t, minEditorHeight(t))
	if m.editFocus != 1 {
		t.Fatalf("focus = %d, want Back", m.editFocus)
	}

	m, _ = tap(t, m, "field-front")
	if m.editFocus != 0 {
		t.Fatalf("focus = %d after tapping Front, want 0", m.editFocus)
	}

	m, _ = tap(t, m, "btn-save")
	if m.state != stateAddPreview {
		t.Fatalf("state = %d, want stateAddPreview", m.state)
	}
}

// Below the minimum the editor overflows: the Front label is clipped away but
// the input is visible and must stay tappable through its own zone.
func TestTapFrontInputWithClippedLabel(t *testing.T) {
	found := false

	for h := 1; h < minEditorHeight(t); h++ {
		m := editorAt(t, h)
		scanAndSettle(t, m, "")
		m.zones.Clear("field-front-label")
		m.zones.Clear("field-front")
		scanAndSettle(t, m, clipToHeight(m.render(), m.height))

		if !m.zones.Get("field-front-label").IsZero() || m.zones.Get("field-front").IsZero() {
			continue
		}

		found = true

		m, _ = tap(t, m, "field-front")
		if m.editFocus != 0 {
			t.Fatalf("height %d: focus = %d, want 0", h, m.editFocus)
		}
	}

	if !found {
		t.Fatal("no height clips the label but keeps the input")
	}
}

func TestX10ReleaseAfterRightPressIgnored(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Hund")

	x, y := zoneCenter(t, m, "btn-clear")

	m, _ = update(t, m, mouse(x, y, tea.MouseActionPress, tea.MouseButtonRight))
	m, _ = update(t, m, mouse(x, y, tea.MouseActionRelease, tea.MouseButtonNone))

	if m.input.Value() != "Hund" {
		t.Fatalf("value = %q, want unchanged", m.input.Value())
	}
}

func TestTapWrappedSecondRowButton(t *testing.T) {
	m := New(usecasetest.FakeService{}, "Deutsch")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 40, Height: 30})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	_, lookupY := zoneCenter(t, m, "btn-lookup")
	_, backY := zoneCenter(t, m, "btn-back")

	if m.zones.Get("btn-back").StartY <= m.zones.Get("btn-lookup").StartY || backY <= lookupY {
		t.Fatalf("precondition: btn-back must wrap below btn-lookup")
	}

	m, _ = tap(t, m, "btn-back")
	if m.state != stateModePick {
		t.Fatalf("state = %d, want stateModePick", m.state)
	}
}
