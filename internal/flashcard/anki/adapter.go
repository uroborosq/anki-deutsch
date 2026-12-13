// Package anki adapts the low-level AnkiConnect client to the deckbuilder's
// Cards outbound port, translating between the flashcard domain model and the
// AnkiConnect DTOs.
package anki

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"anki/internal/flashcard"
	"anki/pkg/ankiconnect"
)

// Adapter implements the deckbuilder Cards port on top of an AnkiConnect client.
type Adapter struct {
	client   *ankiconnect.Client
	noteType flashcard.NoteType

	mu    sync.Mutex
	ready bool // the note type is known to exist in Anki
}

// NewAdapter returns an Adapter that creates new notes with
// flashcard.DefaultNoteType, creating that note type in Anki on first use.
func NewAdapter(client *ankiconnect.Client) *Adapter {
	return &Adapter{client: client, noteType: flashcard.DefaultNoteType()}
}

// Add creates a note in deck and returns its new id.
func (a *Adapter) Add(ctx context.Context, deck flashcard.DeckName, note flashcard.Note) (uint64, error) {
	if err := a.ensureNoteType(ctx); err != nil {
		return 0, err
	}

	return a.client.AddNote(ctx, ankiconnect.AddNoteParams{
		DeckName:  string(deck),
		ModelName: a.noteType.Name,
		Fields: map[string]string{
			flashcard.FieldFront:       note.Front,
			flashcard.FieldBack:        note.Back,
			flashcard.FieldTranslation: note.Translation,
		},
		Tags: note.Tags,
	})
}

// ensureNoteType makes sure Anki has the note type: it creates a missing one
// and refuses one that lacks a field, since a note type of that name is the
// user's and is never modified. Only success is remembered, so a failure (Anki
// not ready, a field missing) is checked again on the next add.
func (a *Adapter) ensureNoteType(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.ready {
		return nil
	}

	names, err := a.client.ModelNames(ctx)
	if err != nil {
		return err
	}

	if slices.Contains(names, a.noteType.Name) {
		fields, err := a.client.ModelFieldNames(ctx, a.noteType.Name)
		if err != nil {
			return err
		}

		if missing := a.noteType.MissingField(fields); missing != "" {
			return fmt.Errorf("note type %q lacks field %q", a.noteType.Name, missing)
		}
	} else if err := a.client.CreateModel(ctx, createModelParams(a.noteType)); err != nil {
		return err
	}

	a.ready = true

	return nil
}

func createModelParams(nt flashcard.NoteType) ankiconnect.CreateModelParams {
	templates := make([]ankiconnect.CardTemplate, len(nt.Templates))
	for i, t := range nt.Templates {
		templates[i] = ankiconnect.CardTemplate{Name: t.Name, Front: t.Question, Back: t.Answer}
	}

	return ankiconnect.CreateModelParams{
		ModelName:     nt.Name,
		InOrderFields: nt.Fields,
		CSS:           nt.CSS,
		CardTemplates: templates,
	}
}

// Decks lists all deck names.
func (a *Adapter) Decks(ctx context.Context) ([]flashcard.DeckName, error) {
	names, err := a.client.DeckNames(ctx)
	if err != nil {
		return nil, err
	}

	decks := make([]flashcard.DeckName, len(names))
	for i, name := range names {
		decks[i] = flashcard.DeckName(name)
	}

	return decks, nil
}

// FindIncomplete returns the notes in deck whose Back is still blank.
func (a *Adapter) FindIncomplete(ctx context.Context, deck flashcard.DeckName) ([]flashcard.Note, error) {
	ids, err := a.client.FindNotes(ctx, fmt.Sprintf("deck:%q", deck))
	if err != nil {
		return nil, err
	}

	infos, err := a.client.NotesInfo(ctx, ids)
	if err != nil {
		return nil, err
	}

	var incomplete []flashcard.Note

	for _, info := range infos {
		note := flashcard.Note{
			ID:    info.NoteID,
			Front: info.Fields[flashcard.FieldFront].Value,
			Back:  info.Fields[flashcard.FieldBack].Value,
			// Absent (and so empty) for note types without the field.
			Translation: info.Fields[flashcard.FieldTranslation].Value,
			Tags:        info.Tags,
		}
		if !note.IsComplete() {
			incomplete = append(incomplete, note)
		}
	}

	return incomplete, nil
}

// Update overwrites the given fields of the note with id. AnkiConnect itself
// drops the names the note's type does not have, which is what the port asks
// for: a scan's Translation is simply not written to a Front/Back note.
func (a *Adapter) Update(ctx context.Context, id uint64, fields map[string]string) error {
	return a.client.UpdateNoteFields(ctx, id, fields)
}
