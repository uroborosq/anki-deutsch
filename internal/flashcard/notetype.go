package flashcard

import "slices"

// Field names of the notes this app writes.
const (
	FieldFront       = "Front"
	FieldBack        = "Back"
	FieldTranslation = "Translation"
)

// CardTemplate is one card a note type generates per note.
type CardTemplate struct {
	Name     string
	Question string
	Answer   string
}

// NoteType is an Anki note type (model): its fields in order, the cards it
// generates and their styling.
type NoteType struct {
	Name      string
	Fields    []string
	Templates []CardTemplate
	CSS       string
}

// DefaultNoteType is the note type every new note is created with, the same on
// the desktop and on Android. It yields two cards per note: German to Russian,
// and Russian to German. The reverse question is the Translation field alone,
// because Back also holds the word forms and the German meaning, which would
// give the answer away; with an empty Translation Anki creates no reverse card.
func DefaultNoteType() NoteType {
	return NoteType{
		Name:   "anki-deutsch",
		Fields: []string{FieldFront, FieldBack, FieldTranslation},
		Templates: []CardTemplate{
			{
				Name:     "Deutsch → Russisch",
				Question: "{{Front}}",
				Answer:   "{{FrontSide}}<hr id=answer>{{Back}}",
			},
			{
				Name:     "Russisch → Deutsch",
				Question: "{{#Translation}}{{Translation}}{{/Translation}}",
				Answer:   "{{FrontSide}}<hr id=answer>{{Front}}<br><br>{{Back}}",
			},
		},
		// Anki's stock card styling, plus pre-wrap: Back is stored with plain
		// line breaks, which HTML would otherwise collapse.
		CSS: ".card { font-family: arial; font-size: 20px; text-align: center; " +
			"color: black; background-color: white; white-space: pre-wrap; }",
	}
}

// MissingField returns the first field of t that is absent from have, or ""
// when a note type with the fields have can hold t's notes.
func (t NoteType) MissingField(have []string) string {
	for _, f := range t.Fields {
		if !slices.Contains(have, f) {
			return f
		}
	}

	return ""
}
