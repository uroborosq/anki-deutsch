// Package usecase is the application/use-case layer of the deckbuilder core. It
// declares the ports it needs (consumer-defined interfaces) and orchestrates the
// lexicon and flashcard subdomains. Adapters satisfy the outbound ports
// structurally without importing this package.
package usecase

import (
	"context"

	"anki/internal/deckbuilder"
	"anki/internal/flashcard"
	"anki/internal/lexicon"
)

// Dictionary is the outbound port for looking up a German word. Implemented by
// lexicon/wiktionary and lexicon/wiktextract.
type Dictionary interface {
	// Lookup returns every entry spelled lemma, ignoring case, in dump order.
	// It never returns an empty slice: no entry is lexicon.ErrNotFound.
	Lookup(ctx context.Context, lemma string) ([]lexicon.Word, error)
}

// Completer is an optional capability of a Dictionary: suggestions for a
// partly typed word.
type Completer interface {
	Complete(ctx context.Context, text string, limit int) ([]lexicon.Match, error)
}

// Cards is the outbound port for the Anki card store. Implemented by
// flashcard/anki and flashcard/ankidroid.
type Cards interface {
	Add(ctx context.Context, deck flashcard.DeckName, note flashcard.Note) (uint64, error)
	Decks(ctx context.Context) ([]flashcard.DeckName, error)
	// FindIncomplete returns the notes of deck whose Back is blank. A note's
	// Translation is empty when its note type has no such field.
	FindIncomplete(ctx context.Context, deck flashcard.DeckName) ([]flashcard.Note, error)
	// Update overwrites the named fields of a note. A field the note's type
	// does not have is skipped without an error: a scan proposes Translation
	// for every note, and older note types have only Front and Back.
	Update(ctx context.Context, id uint64, fields map[string]string) error
}

// Service is the inbound port driven by the UI. The concrete implementation is
// the private service struct; the TUI depends on this interface only.
type Service interface {
	// PreviewWord looks up a word and builds the variants (one per distinct
	// entry) that would be added, without writing to Anki, so the UI can show
	// them for confirmation.
	PreviewWord(ctx context.Context, lemma string) ([]deckbuilder.Variant, error)
	// AddNote stores an already-built (and user-confirmed) Note in the deck.
	AddNote(ctx context.Context, deck flashcard.DeckName, note flashcard.Note) (uint64, error)
	// Complete suggests spellings for a partly typed word.
	Complete(ctx context.Context, text string) ([]deckbuilder.Completion, error)
	ScanDeck(ctx context.Context, deck flashcard.DeckName) ([]deckbuilder.Suggestion, error)
	Apply(ctx context.Context, suggestions []deckbuilder.Suggestion) (updated, skipped int, err error)
	Decks(ctx context.Context) ([]flashcard.DeckName, error)
}
