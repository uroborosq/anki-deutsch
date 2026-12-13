package flashcard_test

import (
	"slices"
	"strings"
	"testing"

	"anki/internal/flashcard"
)

func TestDefaultNoteType(t *testing.T) {
	nt := flashcard.DefaultNoteType()

	if nt.Name != "anki-deutsch" {
		t.Errorf("Name = %q", nt.Name)
	}

	if want := []string{"Front", "Back", "Translation"}; !slices.Equal(nt.Fields, want) {
		t.Errorf("Fields = %v, want %v", nt.Fields, want)
	}

	if len(nt.Templates) != 2 {
		t.Fatalf("got %d templates, want 2", len(nt.Templates))
	}

	if got := nt.Templates[0].Name; got != "Deutsch → Russisch" {
		t.Errorf("template 0 name = %q", got)
	}

	if got := nt.Templates[0].Question; got != "{{Front}}" {
		t.Errorf("template 0 question = %q", got)
	}

	reverse := nt.Templates[1]
	if reverse.Name != "Russisch → Deutsch" {
		t.Errorf("template 1 name = %q", reverse.Name)
	}

	// Anki creates no card for an empty question: the whole reverse question
	// hangs on Translation.
	if !strings.HasPrefix(reverse.Question, "{{#Translation}}") ||
		!strings.HasSuffix(reverse.Question, "{{/Translation}}") {
		t.Errorf("reverse question is not conditional on Translation: %q", reverse.Question)
	}

	if strings.Contains(reverse.Question, "{{Back}}") || strings.Contains(reverse.Question, "{{Front}}") {
		t.Errorf("reverse question leaks the answer: %q", reverse.Question)
	}

	if !strings.Contains(nt.CSS, "white-space: pre-wrap") {
		t.Errorf("CSS does not keep line breaks: %q", nt.CSS)
	}
}

func TestMissingField(t *testing.T) {
	nt := flashcard.DefaultNoteType()

	if got := nt.MissingField([]string{"Front", "Back"}); got != "Translation" {
		t.Errorf("MissingField = %q, want Translation", got)
	}

	if got := nt.MissingField([]string{"Back", "Translation", "Front", "Extra"}); got != "" {
		t.Errorf("MissingField = %q, want none", got)
	}
}
