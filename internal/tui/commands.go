package tui

import (
	"context"
	"errors"

	tea "github.com/charmbracelet/bubbletea"

	"anki/internal/deckbuilder"
	"anki/internal/flashcard"
)

// Messages flowing back into Update from the asynchronous Service commands. Each
// Service call has a success message and an error message so Update can branch on
// the message type alone.
type (
	decksMsg     struct{ decks []flashcard.DeckName }
	decksErrMsg  struct{ err error }
	lookupErrMsg struct{ err error }

	previewDoneMsg struct{ variants []deckbuilder.Variant }

	// completeMsg carries the completions for text; a failed Complete yields
	// no items, so the block simply disappears.
	completeMsg struct {
		text  string
		items []deckbuilder.Completion
	}

	addDoneMsg struct{ id uint64 }
	addErrMsg  struct{ err error }

	// addBatchDoneMsg reports a multi-variant add, one result per checked
	// note in list order. A failed note does not stop the ones after it.
	addBatchDoneMsg struct{ results []addResult }

	scanDoneMsg struct{ suggestions []deckbuilder.Suggestion }
	scanErrMsg  struct{ err error }

	// applyDoneMsg reports an Apply of the chosen suggestions: failed counts
	// the updates Anki rejected (the chosen ones are never skipped).
	applyDoneMsg struct {
		updated int
		failed  int
	}
	applyErrMsg struct{ err error }
)

// addResult is the outcome of adding one note of a batch.
type addResult struct {
	front string
	id    uint64
	err   error
}

// errNoVariants guards against a PreviewWord that returns no variants and no
// error, which the port rules out.
var errNoVariants = errors.New("no card for this word")

// decksCmd fetches the deck list. Fired from Init when no default deck is set.
func decksCmd(svc Service) tea.Cmd {
	return func() tea.Msg {
		decks, err := svc.Decks(context.Background())
		if err != nil {
			return decksErrMsg{err}
		}

		return decksMsg{decks}
	}
}

// previewWordCmd looks up a word and builds its card without writing to Anki,
// so the UI can show it for confirmation.
func previewWordCmd(svc Service, lemma string) tea.Cmd {
	return func() tea.Msg {
		variants, err := svc.PreviewWord(context.Background(), lemma)
		if err != nil {
			return lookupErrMsg{err}
		}

		if len(variants) == 0 {
			return lookupErrMsg{errNoVariants}
		}

		return previewDoneMsg{variants}
	}
}

// completeCmd asks for completions of the typed text.
func completeCmd(svc Service, text string) tea.Cmd {
	return func() tea.Msg {
		items, err := svc.Complete(context.Background(), text)
		if err != nil {
			return completeMsg{text: text}
		}

		return completeMsg{text: text, items: items}
	}
}

// addNoteCmd stores a previewed, confirmed note in the deck.
func addNoteCmd(svc Service, deck flashcard.DeckName, note flashcard.Note) tea.Cmd {
	return func() tea.Msg {
		id, err := svc.AddNote(context.Background(), deck, note)
		if err != nil {
			return addErrMsg{err}
		}

		return addDoneMsg{id}
	}
}

// addBatchCmd stores the checked variants one after another, in order.
func addBatchCmd(svc Service, deck flashcard.DeckName, notes []flashcard.Note) tea.Cmd {
	return func() tea.Msg {
		results := make([]addResult, 0, len(notes))
		for _, n := range notes {
			id, err := svc.AddNote(context.Background(), deck, n)
			results = append(results, addResult{front: n.Front, id: id, err: err})
		}

		return addBatchDoneMsg{results}
	}
}

// scanDeckCmd scans a deck for incomplete notes and returns suggestions.
func scanDeckCmd(svc Service, deck flashcard.DeckName) tea.Cmd {
	return func() tea.Msg {
		suggestions, err := svc.ScanDeck(context.Background(), deck)
		if err != nil {
			return scanErrMsg{err}
		}

		return scanDoneMsg{suggestions}
	}
}

// applyCmd applies the chosen suggestions.
func applyCmd(svc Service, suggestions []deckbuilder.Suggestion) tea.Cmd {
	return func() tea.Msg {
		// Only selected, fillable suggestions are passed, so Apply's skipped
		// count is the updates Anki rejected.
		updated, failed, err := svc.Apply(context.Background(), suggestions)
		if err != nil {
			return applyErrMsg{err}
		}

		return applyDoneMsg{updated: updated, failed: failed}
	}
}
