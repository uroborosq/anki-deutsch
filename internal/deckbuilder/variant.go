package deckbuilder

import "anki/internal/flashcard"

// Variant is one card that a looked-up spelling can produce: homographs yield
// several, one per distinct entry (or group of merged entries).
type Variant struct {
	Note        flashcard.Note
	Preselected bool
	ProperName  bool // every merged entry is a proper name
}

// Completion is one spelling suggested while the user types a word. Lemma and
// Gloss are displayed; Text is what the input becomes when the row is picked:
// the leading article or "sich" exactly as typed, then the lemma ("der Se" and
// "See" give "der See"), so the hint the user typed keeps narrowing homographs.
type Completion struct{ Lemma, Gloss, Text string }
