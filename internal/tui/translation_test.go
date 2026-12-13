package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"anki/internal/deckbuilder/usecase/usecasetest"
	"anki/internal/flashcard"
)

// previewOf opens the preview of a looked-up note.
func previewOf(t *testing.T, note flashcard.Note) *Model {
	t.Helper()

	m := inputScreen(t, usecasetest.FakeService{})
	m, _ = update(t, m, oneVariant(note))

	if m.state != stateAddPreview {
		t.Fatalf("state = %d, want stateAddPreview", m.state)
	}

	return m
}

var hund = flashcard.Note{Front: "der Hund", Back: "собака\nPlural: die Hunde", Translation: "собака"}

func TestEditorKeepsTranslation(t *testing.T) {
	m := previewOf(t, hund)
	m.do(actEdit)

	if got := m.editTranslation.Value(); got != "собака" {
		t.Fatalf("editor Translation = %q, want собака", got)
	}

	m.editTranslation.SetValue("  пёс ")
	m.do(actSave)

	if m.previewNote.Translation != "пёс" {
		t.Fatalf("Translation = %q, want пёс", m.previewNote.Translation)
	}

	// A dictionary card whose Translation was cleared gets no reverse card:
	// nothing is copied in behind the user's back.
	m.do(actEdit)
	m.editTranslation.SetValue("")
	m.do(actSave)

	if m.previewNote.Translation != "" {
		t.Fatalf("Translation = %q, want empty", m.previewNote.Translation)
	}
}

func TestManualEditorCopiesBack(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Hund")
	m.do(actManual)

	if got := m.editTranslation.Value(); got != "" {
		t.Fatalf("manual editor Translation = %q, want empty", got)
	}

	// A hand-written Back is the translation, so it is the reverse question.
	m.editBack.SetValue("собака\nпёс")
	m.do(actSave)

	if m.previewNote.Translation != "собака\nпёс" {
		t.Fatalf("Translation = %q, want the whole Back", m.previewNote.Translation)
	}
}

func TestManualEditorKeepsTypedTranslation(t *testing.T) {
	m := inputScreen(t, usecasetest.FakeService{})
	m.input.SetValue("Hund")
	m.do(actManual)

	m.editBack.SetValue("собака\nдомашнее животное")
	m.editTranslation.SetValue("собака")
	m.do(actSave)

	if m.previewNote.Translation != "собака" {
		t.Fatalf("Translation = %q, want собака", m.previewNote.Translation)
	}
}

func TestPreviewShowsReverse(t *testing.T) {
	out := previewOf(t, hund).render()
	if !strings.Contains(out, "Reverse") || strings.Count(out, "собака") != 2 {
		t.Errorf("preview does not show the reverse question:\n%s", out)
	}

	bare := flashcard.Note{Front: "das Haus", Back: "Plural: die Häuser"}

	out = previewOf(t, bare).render()
	if !strings.Contains(out, "Reverse") || !strings.Contains(out, "—") {
		t.Errorf("preview does not say there is no reverse card:\n%s", out)
	}
}

func TestEditorTabReachesTranslation(t *testing.T) {
	m := previewOf(t, hund)
	m.do(actEdit)

	for _, want := range []int{1, 2, 0} {
		m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyTab})
		if m.editFocus != want {
			t.Fatalf("focus = %d, want %d", m.editFocus, want)
		}
	}
}

func TestTapTranslationField(t *testing.T) {
	m := previewOf(t, hund)
	m.do(actEdit)

	m, _ = tap(t, m, "field-translation")
	if m.editFocus != 2 {
		t.Fatalf("focus = %d after tapping Translation, want 2", m.editFocus)
	}

	// What is typed now lands in Translation, not in Back.
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})
	if m.editTranslation.Value() != "собака!" || strings.Contains(m.editBack.Value(), "!") {
		t.Fatalf("typed into the wrong field: translation=%q back=%q", m.editTranslation.Value(), m.editBack.Value())
	}
}
