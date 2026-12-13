// Package deckbuilder is the core subdomain: turning bare German words into rich
// Anki cards (single-word add and whole-deck scan/fill). Its root package holds
// only the model; the use-case layer lives in the deckbuilder/usecase
// subpackage.
package deckbuilder

// Choice is one candidate enrichment of a note: a dictionary variant the user
// can pick for a scanned note.
type Choice struct {
	Front   string // the variant's card front, for display ("der See")
	Fields  map[string]string
	Preview string
}

// Suggestion is a proposed enrichment of one existing note produced by a deck
// scan. Choices holds the candidate variants (empty when Skipped, otherwise at
// least one); Chosen indexes the active one and Front, Fields and Preview mirror
// it. Fields holds the note fields to overwrite: always "Back", and
// "Translation" when the dictionary has one and the note has none yet. When
// Skipped is true the lookup failed and Reason explains why.
type Suggestion struct {
	NoteID  uint64
	Lemma   string
	Front   string            // mirrors Choices[Chosen]
	Fields  map[string]string // mirrors Choices[Chosen]
	Preview string            // mirrors Choices[Chosen]
	Skipped bool
	Reason  string
	Choices []Choice // empty when Skipped, otherwise >= 1
	Chosen  int
}

// Ambiguous reports whether the user has more than one variant to pick from.
func (s Suggestion) Ambiguous() bool { return len(s.Choices) > 1 }

// Choose returns a copy with choice i active; i wraps modulo len(Choices). It is
// a no-op when there are no choices.
func (s Suggestion) Choose(i int) Suggestion {
	n := len(s.Choices)
	if n == 0 {
		return s
	}

	i = ((i % n) + n) % n
	c := s.Choices[i]
	s.Chosen = i
	s.Front = c.Front
	s.Fields = c.Fields
	s.Preview = c.Preview

	return s
}
