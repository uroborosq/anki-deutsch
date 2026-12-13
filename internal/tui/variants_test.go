package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"anki/internal/deckbuilder"
	"anki/internal/deckbuilder/usecase/usecasetest"
	"anki/internal/flashcard"
)

var (
	derSee = flashcard.Note{Front: "der See", Back: "озеро\n(m) See, -n", Tags: []string{"german"}}
	dieSee = flashcard.Note{Front: "die See", Back: "море", Tags: []string{"german"}}
)

// seeVariants is der See (preselected) and die See (not preselected).
func seeVariants() []deckbuilder.Variant {
	return []deckbuilder.Variant{
		{Note: derSee, Preselected: true},
		{Note: dieSee},
	}
}

// variantsScreen looks "See" up and lands on the variants screen.
func variantsScreen(t *testing.T, svc usecasetest.FakeService) *Model {
	t.Helper()

	m := inputScreen(t, svc)
	m, _ = update(t, m, runes("See"))
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = update(t, m, previewDoneMsg{variants: seeVariants()})

	if m.state != stateAddVariants {
		t.Fatalf("state = %d, want stateAddVariants", m.state)
	}

	return m
}

func buttonLabel(t *testing.T, m *Model, id string) string {
	t.Helper()

	for _, b := range m.buttons() {
		if b.id == id {
			return b.label
		}
	}

	t.Fatalf("no %q button on state %d", id, m.state)

	return ""
}

func TestSingleVariantGoesToPreview(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m, _ = update(t, m, previewDoneMsg{variants: []deckbuilder.Variant{{Note: derSee}}})

	if m.state != stateAddPreview || m.previewNote.Front != "der See" {
		t.Fatalf("state=%d front=%q, want the preview of der See", m.state, m.previewNote.Front)
	}

	if got := buttonIDs(m.buttons()); !slices.Equal(got, []string{"add", "edit", "cancel"}) {
		t.Fatalf("buttons = %v, want the preview's add, edit, cancel", got)
	}
}

func TestVariantsScreen(t *testing.T) {
	m := variantsScreen(t, usecasetest.FakeService{})

	out := m.render()
	for _, want := range []string{"See — 2 variants", "[x]", "der See", "озеро", "[ ]", "die See", "море"} {
		if !strings.Contains(out, want) {
			t.Fatalf("view is missing %q:\n%s", want, out)
		}
	}

	if strings.Contains(out, "(m) See") {
		t.Fatalf("row should show only the first line of the back:\n%s", out)
	}

	if got := buttonLabel(t, m, "add"); got != "Add (1)" {
		t.Fatalf("add label = %q, want Add (1)", got)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeySpace})

	if got := buttonLabel(t, m, "add"); got != "Add (2)" {
		t.Fatalf("add label = %q, want Add (2)", got)
	}
}

func TestVariantsProperNameMarked(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m, _ = update(t, m, previewDoneMsg{variants: []deckbuilder.Variant{
		{Note: flashcard.Note{Front: "die Liebe", Back: "любовь"}, Preselected: true},
		{Note: flashcard.Note{Front: "Liebe", Back: "фамилия"}, ProperName: true},
	}})

	if out := m.render(); !strings.Contains(out, "Liebe (name)") || strings.Contains(out, "die Liebe (name)") {
		t.Fatalf("only the proper name should be marked (name):\n%s", out)
	}
}

func TestTapVariantRowToggles(t *testing.T) {
	m := variantsScreen(t, usecasetest.FakeService{})

	m, _ = tap(t, m, zoneVariantRow+"1")
	if m.variantCursor != 1 || !m.variantChecked[1] {
		t.Fatalf("cursor=%d checked=%v, want row 1 checked", m.variantCursor, m.variantChecked)
	}

	m, _ = tap(t, m, zoneVariantRow+"0")
	if m.variantCursor != 0 || m.variantChecked[0] {
		t.Fatalf("cursor=%d checked=%v, want row 0 unchecked", m.variantCursor, m.variantChecked)
	}

	if end := m.zones.Get(zoneVariantRow + "0").EndX; end < 90 {
		t.Fatalf("variant row EndX = %d, want the row tappable across the width", end)
	}
}

func TestVariantsAddAll(t *testing.T) {
	var added []string

	svc := usecasetest.FakeService{
		AddNoteFunc: func(_ context.Context, _ flashcard.DeckName, n flashcard.Note) (uint64, error) {
			added = append(added, n.Front)
			return uint64(len(added)), nil
		},
	}
	m := variantsScreen(t, svc)
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeySpace})

	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.state != stateAddSaving {
		t.Fatalf("state = %d, want stateAddSaving", m.state)
	}

	msg, ok := findMsg[addBatchDoneMsg](t, cmd)
	if !ok || !slices.Equal(added, []string{"der See", "die See"}) {
		t.Fatalf("added %v (done %v), want der See then die See", added, ok)
	}

	m, _ = update(t, m, msg)
	if m.state != stateAddResult || !strings.Contains(m.render(), "Added 2 of 2") {
		t.Fatalf("state=%d, want result Added 2 of 2:\n%s", m.state, m.render())
	}

	// Every card was added: the next word starts from an empty input.
	m, _ = update(t, m, runes("x"))
	if m.state != stateAddInput || m.input.Value() != "" {
		t.Fatalf("state=%d input=%q, want an empty input", m.state, m.input.Value())
	}
}

func TestVariantsPartialFailure(t *testing.T) {
	m := variantsScreen(t, usecasetest.FakeService{})
	m.state = stateAddSaving

	m, _ = update(t, m, addBatchDoneMsg{results: []addResult{
		{front: "der See", id: 5},
		{front: "die See", err: errors.New("duplicate")},
	}})

	out := m.render()
	if m.state != stateAddResult || !strings.Contains(out, "Added 1 of 2") ||
		!strings.Contains(out, "die See") || !strings.Contains(out, "duplicate") {
		t.Fatalf("state=%d, want Added 1 of 2 and the failed die See with its error:\n%s", m.state, out)
	}

	// A card failed: the word is kept so it can be retried, as on Android.
	m, _ = update(t, m, runes("x"))
	if m.state != stateAddInput || m.input.Value() != "See" {
		t.Fatalf("state=%d input=%q, want the word See kept", m.state, m.input.Value())
	}
}

func TestAddBatchCmdContinuesAfterFailure(t *testing.T) {
	svc := usecasetest.FakeService{
		AddNoteFunc: func(_ context.Context, _ flashcard.DeckName, n flashcard.Note) (uint64, error) {
			if n.Front == "der See" {
				return 0, errors.New("duplicate")
			}

			return 9, nil
		},
	}

	got := addBatchCmd(svc, "D", []flashcard.Note{derSee, dieSee})().(addBatchDoneMsg).results
	if len(got) != 2 || got[0].err == nil || got[0].front != "der See" || got[1].err != nil || got[1].id != 9 {
		t.Fatalf("results = %+v, want der See failed and die See added as 9", got)
	}
}

func TestPreviewWordCmdWithoutVariantsIsLookupError(t *testing.T) {
	svc := usecasetest.FakeService{
		PreviewWordFunc: func(_ context.Context, _ string) ([]deckbuilder.Variant, error) {
			return nil, nil
		},
	}

	if _, ok := previewWordCmd(svc, "See")().(lookupErrMsg); !ok {
		t.Fatalf("an empty variant list must be a lookup error")
	}
}

func TestVariantsAddDisabledWhenNoneChecked(t *testing.T) {
	m := variantsScreen(t, usecasetest.FakeService{})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeySpace}) // uncheck der See

	if got := buttonLabel(t, m, "add"); got != "Add (0)" {
		t.Fatalf("add label = %q, want Add (0)", got)
	}

	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.state != stateAddVariants || cmd != nil {
		t.Fatalf("state=%d cmd nil=%v, want nothing to happen", m.state, cmd == nil)
	}

	m, cmd = tap(t, m, "btn-add")
	if m.state != stateAddVariants || cmd != nil {
		t.Fatalf("tap: state=%d cmd nil=%v, want nothing to happen", m.state, cmd == nil)
	}
}

func TestVariantsEditReturns(t *testing.T) {
	m := variantsScreen(t, usecasetest.FakeService{})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})

	m, _ = update(t, m, runes("e"))
	if m.state != stateAddEdit || m.editFront.Value() != "die See" || m.editBack.Value() != "море" {
		t.Fatalf("state=%d front=%q back=%q, want the editor on die See", m.state, m.editFront.Value(), m.editBack.Value())
	}

	m.editBack.SetValue("Ostsee")

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.state != stateAddVariants || !strings.Contains(m.render(), "Ostsee") {
		t.Fatalf("state=%d, want the variants screen showing the edit:\n%s", m.state, m.render())
	}

	if n := m.variants[1].Note; n.Back != "Ostsee" || !slices.Equal(n.Tags, []string{"german"}) {
		t.Fatalf("variant 1 = %+v, want the edited back with its tags kept", n)
	}

	// Esc from the editor discards and returns to the variants, too.
	m, _ = tap(t, m, "btn-edit")
	m.editBack.SetValue("discarded")

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.state != stateAddVariants || m.variants[1].Note.Back != "Ostsee" {
		t.Fatalf("state=%d back=%q, want the variants screen unchanged", m.state, m.variants[1].Note.Back)
	}
}

func TestVariantsCancelKeepsWord(t *testing.T) {
	m := variantsScreen(t, usecasetest.FakeService{})

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.state != stateAddInput || m.input.Value() != "See" {
		t.Fatalf("state=%d input=%q, want the input holding See", m.state, m.input.Value())
	}
}

// seeSuggestion is a scanned note "See" with two candidate fillings.
func seeSuggestion() deckbuilder.Suggestion {
	return deckbuilder.Suggestion{
		NoteID: 1,
		Lemma:  "See",
		Choices: []deckbuilder.Choice{
			{Front: "der See", Fields: map[string]string{"Back": "озеро"}, Preview: "озеро"},
			{Front: "die See", Fields: map[string]string{"Back": "море"}, Preview: "море"},
		},
	}.Choose(0)
}

func singleSuggestion() deckbuilder.Suggestion {
	return deckbuilder.Suggestion{
		NoteID:  2,
		Lemma:   "Hund",
		Choices: []deckbuilder.Choice{{Front: "der Hund", Fields: map[string]string{"Back": "собака"}, Preview: "собака"}},
	}.Choose(0)
}

func TestScanAmbiguousRow(t *testing.T) {
	var applied []deckbuilder.Suggestion

	m := New(usecasetest.FakeService{
		ApplyFunc: func(_ context.Context, s []deckbuilder.Suggestion) (int, int, error) {
			applied = s
			return len(s), 0, nil
		},
	}, "Deutsch")
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = update(t, m, scanDoneMsg{suggestions: []deckbuilder.Suggestion{seeSuggestion()}})

	if m.selected[0] || !strings.Contains(m.render(), "? 1/2") || !strings.Contains(m.render(), "der See") {
		t.Fatalf("selected=%v, want an unchecked row showing ? 1/2 der See:\n%s", m.selected[0], m.render())
	}

	m, _ = update(t, m, runes("v"))
	if out := m.render(); !strings.Contains(out, "? 2/2") || !strings.Contains(out, "die See") || m.selected[0] {
		t.Fatalf("after v, want an unchecked ? 2/2 die See:\n%s", out)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeySpace})
	if !m.selected[0] {
		t.Fatalf("space should check the row")
	}

	m, cmd := update(t, m, runes("a"))
	if _, ok := findMsg[applyDoneMsg](t, cmd); !ok || len(applied) != 1 || applied[0].Fields["Back"] != "море" {
		t.Fatalf("applied %+v, want the second choice's fields", applied)
	}
}

func TestScanVariantButtonOnlyWhenAmbiguous(t *testing.T) {
	m := scanScreen(t, 100, 30, []deckbuilder.Suggestion{seeSuggestion(), singleSuggestion()})

	if got := buttonIDs(m.buttons()); !slices.Contains(got, "variant") {
		t.Fatalf("buttons = %v, want a variant button on the ambiguous row", got)
	}

	m, _ = tap(t, m, "btn-variant")
	if m.suggestions[0].Chosen != 1 {
		t.Fatalf("chosen = %d after tapping Variant, want 1", m.suggestions[0].Chosen)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	if got := buttonIDs(m.buttons()); slices.Contains(got, "variant") {
		t.Fatalf("buttons = %v, want no variant button on a single-choice row", got)
	}
}

func TestScanUncheckedAmbiguousCountsSkipped(t *testing.T) {
	m := scanScreen(t, 100, 30, []deckbuilder.Suggestion{seeSuggestion(), singleSuggestion()})

	if !m.selected[1] {
		t.Fatalf("the single-choice row should stay preselected")
	}

	m, _ = update(t, m, runes("a"))
	m, _ = update(t, m, applyDoneMsg{updated: 1})

	if m.skipped != 1 || !strings.Contains(m.render(), "skipped 1") {
		t.Fatalf("skipped = %d, want the unchecked ambiguous row counted:\n%s", m.skipped, m.render())
	}
}

// The summary reports, as on Android: updated, failed (updates Anki rejected)
// and skipped (rows not found plus ambiguous rows left unchecked).
func TestScanSummaryCounts(t *testing.T) {
	notFound := deckbuilder.Suggestion{NoteID: 3, Lemma: "Xyz", Skipped: true, Reason: "not found"}
	unchecked := deckbuilder.Suggestion{NoteID: 4, Lemma: "Tor", Choices: singleSuggestion().Choices}.Choose(0)
	m := scanScreen(t, 100, 30, []deckbuilder.Suggestion{seeSuggestion(), singleSuggestion(), notFound, unchecked})

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeySpace}) // the user unticks Tor

	m, _ = update(t, m, runes("a"))
	m, _ = update(t, m, applyDoneMsg{updated: 0, failed: 1}) // Anki rejected Hund

	out := m.render()
	if !strings.Contains(out, "updated 0") || !strings.Contains(out, "failed 1") || !strings.Contains(out, "skipped 2") {
		t.Fatalf("summary should read updated 0, failed 1, skipped 2 (not found + unchecked ambiguous):\n%s", out)
	}
}
