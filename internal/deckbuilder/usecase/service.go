package usecase

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"anki/internal/deckbuilder"
	"anki/internal/flashcard"
	"anki/internal/lexicon"
)

// service is the concrete Service implementation. It depends only on the ports.
type service struct {
	dict  Dictionary
	cards Cards
}

// NewService wires the use cases to their outbound ports.
func NewService(dict Dictionary, cards Cards) Service {
	return &service{dict: dict, cards: cards}
}

var _ Service = (*service)(nil)

// PreviewWord looks up a word and builds the cards it can produce without
// writing to Anki, so the UI can show them and ask for confirmation. The typed
// article and "sich" narrow homographs; letter case only orders them.
func (s *service) PreviewWord(ctx context.Context, text string) ([]deckbuilder.Variant, error) {
	lemma, h := parseFront(text)

	words, err := s.lookup(ctx, lemma)
	if err != nil {
		return nil, err
	}

	return variants(rank(narrow(words, lemma, h, false), lemma)), nil
}

// lookup is Dictionary.Lookup that also treats an empty result as
// lexicon.ErrNotFound, so a dictionary breaking that promise cannot yield a
// lookup with no cards.
func (s *service) lookup(ctx context.Context, lemma string) ([]lexicon.Word, error) {
	words, err := s.dict.Lookup(ctx, lemma)
	if err == nil && len(words) == 0 {
		return nil, lexicon.ErrNotFound
	}

	return words, err
}

// minCompleteRunes is the shortest typed lemma that triggers suggestions.
const minCompleteRunes = 2

// maxCompletions caps the suggestion rows.
const maxCompletions = 6

// Complete suggests spellings for a partly typed word when the dictionary can.
func (s *service) Complete(ctx context.Context, text string) ([]deckbuilder.Completion, error) {
	lemma, _ := parseFront(text)
	if utf8.RuneCountInString(lemma) < minCompleteRunes {
		return nil, nil
	}

	c, ok := s.dict.(Completer)
	if !ok {
		return nil, nil
	}

	matches, err := c.Complete(ctx, lemma, maxCompletions)
	if err != nil {
		return nil, err
	}

	prefix := strings.Join(leadingHints(text), " ")

	out := make([]deckbuilder.Completion, 0, len(matches))
	for _, m := range matches {
		pick := m.Lemma
		if prefix != "" {
			pick = prefix + " " + m.Lemma
		}

		out = append(out, deckbuilder.Completion{Lemma: m.Lemma, Gloss: gloss(m.Words), Text: pick})
	}

	return out, nil
}

// AddNote stores an already-built Note (typically one returned by PreviewWord
// and confirmed by the user) in the deck.
func (s *service) AddNote(ctx context.Context, deck flashcard.DeckName, note flashcard.Note) (uint64, error) {
	return s.cards.Add(ctx, deck, note)
}

// ScanDeck finds incomplete notes in a deck and proposes enrichments.
func (s *service) ScanDeck(ctx context.Context, deck flashcard.DeckName) ([]deckbuilder.Suggestion, error) {
	notes, err := s.cards.FindIncomplete(ctx, deck)
	if err != nil {
		return nil, err
	}

	suggestions := make([]deckbuilder.Suggestion, 0, len(notes))
	for _, note := range notes {
		lemma, h := parseFront(note.Front)

		words, err := s.lookup(ctx, lemma)
		if err != nil {
			reason := "not found"
			if !errors.Is(err, lexicon.ErrNotFound) {
				reason = err.Error()
			}

			suggestions = append(suggestions, deckbuilder.Suggestion{
				NoteID:  note.ID,
				Lemma:   lemma,
				Skipped: true,
				Reason:  reason,
			})

			continue
		}

		vs := variants(rank(narrow(words, lemma, h, true), lemma))
		choices := make([]deckbuilder.Choice, len(vs))

		// A translation the note already has is the user's own: keep it.
		ownTranslation := strings.TrimSpace(note.Translation) != ""

		for i, v := range vs {
			fields := map[string]string{flashcard.FieldBack: v.Note.Back}
			if v.Note.Translation != "" && !ownTranslation {
				fields[flashcard.FieldTranslation] = v.Note.Translation
			}

			choices[i] = deckbuilder.Choice{
				Front:   v.Note.Front,
				Fields:  fields,
				Preview: v.Note.Back,
			}
		}

		sg := deckbuilder.Suggestion{NoteID: note.ID, Lemma: lemma, Choices: choices}
		suggestions = append(suggestions, sg.Choose(0))
	}

	return suggestions, nil
}

// Apply writes the selected suggestions back to their notes.
func (s *service) Apply(ctx context.Context, suggestions []deckbuilder.Suggestion) (int, int, error) {
	var updated, skipped int

	for _, sg := range suggestions {
		if sg.Skipped {
			skipped++
			continue
		}

		if err := s.cards.Update(ctx, sg.NoteID, sg.Fields); err != nil {
			skipped++
			continue
		}

		updated++
	}

	return updated, skipped, nil
}

// Decks lists the available decks (passthrough so the UI need not know Cards).
func (s *service) Decks(ctx context.Context) ([]flashcard.DeckName, error) {
	return s.cards.Decks(ctx)
}
