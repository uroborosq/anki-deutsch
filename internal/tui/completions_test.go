package tui

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"anki/internal/deckbuilder"
	"anki/internal/deckbuilder/usecase/usecasetest"
)

// findMsg runs cmd (unwrapping batches, children concurrently) and returns the
// first message of type T it produces. Commands that never produce T, such as a
// cursor blink, are left running and do not delay the result.
func findMsg[T tea.Msg](t *testing.T, cmd tea.Cmd) (T, bool) {
	t.Helper()

	var zero T

	if cmd == nil {
		return zero, false
	}

	found := make(chan T, 1)
	pending := make(chan struct{}, 64)

	var run func(c tea.Cmd)
	run = func(c tea.Cmd) {
		defer func() { pending <- struct{}{} }()

		switch msg := c().(type) {
		case T:
			select {
			case found <- msg:
			default:
			}
		case tea.BatchMsg:
			for _, child := range msg {
				if child != nil {
					go run(child)
				}
			}
		}
	}

	go run(cmd)

	select {
	case msg := <-found:
		return msg, true
	case <-time.After(2 * time.Second):
		return zero, false
	}
}

var manchCompletions = []deckbuilder.Completion{
	{Lemma: "manch", Gloss: "некоторый", Text: "manch"},
	{Lemma: "manchmal", Gloss: "иногда", Text: "manchmal"},
	{Lemma: "mancher", Gloss: "иной", Text: "mancher"},
}

// typedInput returns the input screen with text typed into the field.
func typedInput(t *testing.T, svc usecasetest.FakeService, text string) (*Model, tea.Cmd) {
	t.Helper()

	m := inputScreen(t, svc)

	return update(t, m, runes(text))
}

// withCompletions returns the input screen with "manch" typed and its
// completions shown.
func withCompletions(t *testing.T) *Model {
	t.Helper()

	m, _ := typedInput(t, usecasetest.FakeService{}, "manch")
	m, _ = update(t, m, completeMsg{text: "manch", items: manchCompletions})

	return m
}

func TestCompletionsShown(t *testing.T) {
	var asked string

	svc := usecasetest.FakeService{
		CompleteFunc: func(_ context.Context, text string) ([]deckbuilder.Completion, error) {
			asked = text
			return manchCompletions, nil
		},
	}

	m, cmd := typedInput(t, svc, "manch")

	msg, ok := findMsg[completeMsg](t, cmd)
	if !ok || asked != "manch" || msg.text != "manch" || len(msg.items) != 3 {
		t.Fatalf("typing issued Complete(%q) -> %+v (found %v), want Complete(manch) with 3 items", asked, msg, ok)
	}

	m, _ = update(t, m, msg)

	out := m.render()
	for _, c := range manchCompletions {
		if !strings.Contains(out, c.Lemma) || !strings.Contains(out, c.Gloss) {
			t.Fatalf("view is missing %q / %q:\n%s", c.Lemma, c.Gloss, out)
		}
	}

	for i := range manchCompletions {
		zoneCenter(t, m, zoneCompletionRow+strconv.Itoa(i))
	}
}

func TestCompletionErrorYieldsNoBlock(t *testing.T) {
	svc := usecasetest.FakeService{
		CompleteFunc: func(_ context.Context, _ string) ([]deckbuilder.Completion, error) {
			return nil, errors.New("offline")
		},
	}

	msg, ok := completeCmd(svc, "manch")().(completeMsg)
	if !ok || msg.text != "manch" || len(msg.items) != 0 {
		t.Fatalf("completeCmd error path returned %#v, want an empty completeMsg", msg)
	}
}

func TestStaleCompletionDropped(t *testing.T) {
	m := withCompletions(t)

	m, _ = update(t, m, completeMsg{text: "manc", items: []deckbuilder.Completion{{Lemma: "Manchester"}}})
	if len(m.completions) != 3 || strings.Contains(m.render(), "Manchester") {
		t.Fatalf("stale completion applied: %+v", m.completions)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.state != stateAddLoading {
		t.Fatalf("state = %d, want stateAddLoading", m.state)
	}

	m, _ = update(t, m, completeMsg{text: "manch", items: []deckbuilder.Completion{{Lemma: "Manchester"}}})
	if len(m.completions) != 3 || m.completions[0].Lemma != "manch" {
		t.Fatalf("completion applied while loading: %+v", m.completions)
	}
}

func TestCompletionEnterLooksUpHighlighted(t *testing.T) {
	m := withCompletions(t)

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})

	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.input.Value() != "manchmal" || m.lastLemma != "manchmal" || m.state != stateAddLoading || cmd == nil {
		t.Fatalf("input=%q lemma=%q state=%d, want lookup of the second lemma", m.input.Value(), m.lastLemma, m.state)
	}
}

// Picking a row keeps the article typed before the lemma, so the lookup still
// narrows the homographs by it.
func TestCompletionPickKeepsArticle(t *testing.T) {
	var looked string

	svc := usecasetest.FakeService{
		PreviewWordFunc: func(_ context.Context, text string) ([]deckbuilder.Variant, error) {
			looked = text
			return []deckbuilder.Variant{{Preselected: true}}, nil
		},
	}

	m, _ := typedInput(t, svc, "der Se")
	m, _ = update(t, m, completeMsg{text: "der Se", items: []deckbuilder.Completion{
		{Lemma: "See", Gloss: "озеро; море", Text: "der See"},
	}})

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})

	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.input.Value() != "der See" || m.lastLemma != "der See" || m.state != stateAddLoading {
		t.Fatalf("input=%q lemma=%q state=%d, want lookup of der See", m.input.Value(), m.lastLemma, m.state)
	}

	if _, ok := findMsg[previewDoneMsg](t, cmd); !ok || looked != "der See" {
		t.Fatalf("PreviewWord(%q), want der See", looked)
	}
}

func TestCompletionHighlightMoves(t *testing.T) {
	m := withCompletions(t)

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})

	if m.compHighlight != 1 {
		t.Fatalf("highlight = %d, want 1", m.compHighlight)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyUp})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyUp})

	if m.compHighlight != -1 {
		t.Fatalf("highlight = %d, want none after up from the first row", m.compHighlight)
	}

	// Editing the text clears the highlight.
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = update(t, m, runes("e"))

	if m.compHighlight != -1 {
		t.Fatalf("highlight = %d, want none after editing", m.compHighlight)
	}
}

func TestCompletionEnterWithoutHighlight(t *testing.T) {
	m := withCompletions(t)

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.lastLemma != "manch" || m.state != stateAddLoading {
		t.Fatalf("lemma=%q state=%d, want lookup of the typed text", m.lastLemma, m.state)
	}

	// Typed text that is not a completion is looked up as typed.
	m, _ = typedInput(t, usecasetest.FakeService{}, "manc")
	m, _ = update(t, m, completeMsg{text: "manc", items: manchCompletions})

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.lastLemma != "manc" || m.state != stateAddLoading {
		t.Fatalf("lemma=%q state=%d, want lookup of manc", m.lastLemma, m.state)
	}
}

func TestCompletionTap(t *testing.T) {
	m := withCompletions(t)

	m, cmd := tap(t, m, zoneCompletionRow+"1")
	if m.input.Value() != "manchmal" || m.lastLemma != "manchmal" || m.state != stateAddLoading || cmd == nil {
		t.Fatalf("input=%q lemma=%q state=%d, want lookup of manchmal", m.input.Value(), m.lastLemma, m.state)
	}
}

func TestNoCompletionsNoBlock(t *testing.T) {
	m, _ := typedInput(t, usecasetest.FakeService{}, "xq")
	before := lipgloss.Height(m.render())

	m, _ = update(t, m, completeMsg{text: "xq"})
	if h := lipgloss.Height(m.render()); h != before {
		t.Fatalf("view grew from %d to %d rows with no completions", before, h)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	if m.compHighlight != -1 || m.input.Value() != "xq" || m.state != stateAddInput {
		t.Fatalf("down changed highlight=%d input=%q state=%d", m.compHighlight, m.input.Value(), m.state)
	}
}

func TestCompletionRowTruncatedToWidth(t *testing.T) {
	m := New(usecasetest.FakeService{}, "Deutsch")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 30, Height: 30})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = update(t, m, runes("lang"))
	m, _ = update(t, m, completeMsg{text: "lang", items: []deckbuilder.Completion{
		{Lemma: "lang", Gloss: strings.Repeat("длинный ", 10)},
	}})

	for line := range strings.SplitSeq(m.View(), "\n") {
		if w := lipgloss.Width(line); w > 30 {
			t.Fatalf("line is %d columns wide, want <= 30: %q", w, line)
		}
	}
}

func TestClearHidesCompletions(t *testing.T) {
	m := withCompletions(t)

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	if len(m.completions) != 0 || strings.Contains(m.render(), "manchmal") {
		t.Fatalf("completions still shown after clear: %+v", m.completions)
	}
}

var sixCompletions = []deckbuilder.Completion{
	{Lemma: "manch", Gloss: "некоторый", Text: "manch"},
	{Lemma: "manche", Gloss: "некоторые", Text: "manche"},
	{Lemma: "mancher", Gloss: "иной", Text: "mancher"},
	{Lemma: "manches", Gloss: "кое-что", Text: "manches"},
	{Lemma: "manchmal", Gloss: "иногда", Text: "manchmal"},
	{Lemma: "mancherlei", Gloss: "разный", Text: "mancherlei"},
}

// On a low window only the completion rows that fit are shown: the input box
// and the footer stay on screen, and the highlight, enter and taps never reach
// a hidden row.
func TestCompletionsFitLowWindow(t *testing.T) {
	// Width 100 keeps the footer to one 3-row line of buttons, so the screen
	// without completions is 10 rows; from 7 rows down the input box is still
	// on screen (only the title, the deck line and the blank line are clipped).
	for h := 7; h <= 17; h++ {
		m := New(usecasetest.FakeService{}, "Deutsch")
		m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: h})
		m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		m, _ = update(t, m, runes("manch"))
		m, _ = update(t, m, completeMsg{text: "manch", items: sixCompletions})

		shown := clamp(h-10, 0, len(sixCompletions))

		out := m.View()
		if lipgloss.Height(out) > h || !strings.Contains(out, "› manch") || !strings.Contains(out, "Lookup") {
			t.Fatalf("height %d: view is %d rows, want <= %d with the input and the footer:\n%s", h, lipgloss.Height(out), h, out)
		}

		for i, c := range sixCompletions {
			if got := strings.Contains(out, c.Gloss); got != (i < shown) {
				t.Fatalf("height %d: row %d (%s) shown = %v, want %v:\n%s", h, i, c.Lemma, got, i < shown, out)
			}
		}

		for range len(sixCompletions) {
			m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
		}

		if m.compHighlight != shown-1 {
			t.Fatalf("height %d: highlight = %d after many downs, want %d (last shown row)", h, m.compHighlight, shown-1)
		}

		if shown < len(sixCompletions) {
			if x, y, ok := zoneCell(t, m, zoneCompletionRow+strconv.Itoa(shown)); ok {
				t.Fatalf("height %d: hidden row %d has a zone at (%d,%d)", h, shown, x, y)
			}
		}

		want := "manch"
		if shown > 0 {
			want = sixCompletions[shown-1].Lemma
		}

		m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		if m.lastLemma != want || m.state != stateAddLoading {
			t.Fatalf("height %d: enter looked up %q (state %d), want %q", h, m.lastLemma, m.state, want)
		}
	}
}

// A highlight on a row that a shrinking window hides is dropped, so enter looks
// up the typed text instead of an invisible lemma.
func TestCompletionHighlightDroppedWhenRowHidden(t *testing.T) {
	m, _ := typedInput(t, usecasetest.FakeService{}, "manch")
	m, _ = update(t, m, completeMsg{text: "manch", items: sixCompletions})

	for range 6 {
		m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	}

	m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 12}) // 2 rows fit
	if m.compHighlight != noHighlight {
		t.Fatalf("highlight = %d, want none once its row is hidden", m.compHighlight)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.lastLemma != "manch" {
		t.Fatalf("enter looked up %q, want the typed manch", m.lastLemma)
	}
}

// zoneCell renders the current screen and reports where zone id landed, if at
// all.
func zoneCell(t *testing.T, m *Model, id string) (int, int, bool) {
	t.Helper()

	scanAndSettle(t, m, "")
	m.zones.Clear(id)
	scanAndSettle(t, m, clipToHeight(m.render(), m.height))

	z := m.zones.Get(id)
	if z.IsZero() {
		return 0, 0, false
	}

	return z.StartX, z.StartY, true
}
