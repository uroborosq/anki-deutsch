// Package ankidroid adapts AnkiDroid's on-device collection to the deckbuilder
// Cards outbound port, translating between the flashcard model and the bridge
// DTOs.
//
// AnkiDroid exposes its collection only through an Android ContentProvider
// (com.ichi2.anki.api, FlashCardsContract), so the actual calls are made in
// Kotlin. This package declares the narrow Store interface it needs from that
// bridge (ports are declared by the consumer). Store uses only gomobile-bindable
// types — string, int64, error — and passes collections as JSON, so the
// gomobile-facing mobile.Bridge, whose method set is identical, satisfies it
// structurally without this package importing mobile.
package ankidroid

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"anki/internal/flashcard"
)

// Store is the bridge to AnkiDroid's ContentProvider, implemented in Kotlin.
type Store interface {
	// DeckNames returns all deck names as a JSON array of strings.
	DeckNames() (string, error)
	// AddNote creates a note with the given Front/Back/Translation fields in
	// deck and returns its id. tags is space-separated, as in Anki itself.
	//
	// noteType is the note type to create the note with, as the JSON object
	// {"name": string, "fields": [string], "templates": [{"name": string,
	// "question": string, "answer": string}], "css": string}. The bridge
	// creates it in AnkiDroid when no note type of that name exists, and fails
	// when one exists without all of the fields.
	AddNote(deck, noteType, front, back, translation, tags string) (int64, error)
	// FindNotes returns the notes of deck as a JSON array of
	// {"id": int, "front": string, "back": string, "translation": string,
	// "tags": [string]}; translation is empty for a note whose type has no
	// Translation field.
	FindNotes(deck string) (string, error)
	// UpdateField overwrites one named field of a note. A field the note's
	// type does not have is skipped without an error.
	UpdateField(noteID int64, field, value string) error
}

// noteTypeDTO is the noteType argument of AddNote.
type noteTypeDTO struct {
	Name      string        `json:"name"`
	Fields    []string      `json:"fields"`
	Templates []templateDTO `json:"templates"`
	CSS       string        `json:"css"`
}

type templateDTO struct {
	Name     string `json:"name"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

func encodeNoteType(nt flashcard.NoteType) (string, error) {
	dto := noteTypeDTO{Name: nt.Name, Fields: nt.Fields, CSS: nt.CSS}
	for _, t := range nt.Templates {
		dto.Templates = append(dto.Templates, templateDTO{Name: t.Name, Question: t.Question, Answer: t.Answer})
	}

	raw, err := json.Marshal(dto)

	return string(raw), err
}

// noteDTO is one element of the FindNotes JSON array.
type noteDTO struct {
	ID          int64    `json:"id"`
	Front       string   `json:"front"`
	Back        string   `json:"back"`
	Translation string   `json:"translation"`
	Tags        []string `json:"tags"`
}

// Adapter implements the deckbuilder Cards port on top of a Store.
//
// The bridge calls are synchronous and cannot be interrupted, so ctx is only
// checked between them.
type Adapter struct {
	store Store
}

// NewAdapter returns an Adapter backed by store.
func NewAdapter(store Store) *Adapter {
	return &Adapter{store: store}
}

// Add creates a note in deck and returns its new id.
func (a *Adapter) Add(ctx context.Context, deck flashcard.DeckName, note flashcard.Note) (uint64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	noteType, err := encodeNoteType(flashcard.DefaultNoteType())
	if err != nil {
		return 0, fmt.Errorf("ankidroid: encode note type: %w", err)
	}

	id, err := a.store.AddNote(
		string(deck), noteType, note.Front, note.Back, note.Translation, strings.Join(note.Tags, " "),
	)
	if err != nil {
		return 0, fmt.Errorf("ankidroid: add note: %w", err)
	}

	if id <= 0 {
		return 0, fmt.Errorf("ankidroid: add note: bridge returned invalid id %d", id)
	}

	return uint64(id), nil
}

// Decks lists all deck names.
func (a *Adapter) Decks(ctx context.Context) ([]flashcard.DeckName, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	raw, err := a.store.DeckNames()
	if err != nil {
		return nil, fmt.Errorf("ankidroid: deck names: %w", err)
	}

	var names []string
	if err := json.Unmarshal([]byte(raw), &names); err != nil {
		return nil, fmt.Errorf("ankidroid: decode deck names: %w", err)
	}

	decks := make([]flashcard.DeckName, len(names))
	for i, name := range names {
		decks[i] = flashcard.DeckName(name)
	}

	return decks, nil
}

// FindIncomplete returns the notes in deck whose Back is still blank.
func (a *Adapter) FindIncomplete(ctx context.Context, deck flashcard.DeckName) ([]flashcard.Note, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	raw, err := a.store.FindNotes(string(deck))
	if err != nil {
		return nil, fmt.Errorf("ankidroid: find notes: %w", err)
	}

	var dtos []noteDTO
	if err := json.Unmarshal([]byte(raw), &dtos); err != nil {
		return nil, fmt.Errorf("ankidroid: decode notes: %w", err)
	}

	var incomplete []flashcard.Note

	for _, d := range dtos {
		if d.ID <= 0 {
			return nil, fmt.Errorf("ankidroid: find notes: invalid note id %d", d.ID)
		}

		note := flashcard.Note{
			ID: uint64(d.ID), Front: d.Front, Back: d.Back, Translation: d.Translation, Tags: d.Tags,
		}
		if !note.IsComplete() {
			incomplete = append(incomplete, note)
		}
	}

	return incomplete, nil
}

// Update overwrites the given fields of the note with id, one bridge call per
// field, in field-name order so behavior is deterministic — except that Back
// goes last. The calls are not atomic, and a note is incomplete only while its
// Back is blank: were Back written first and a later field to fail, the note
// would never be scanned again and stay without that field.
func (a *Adapter) Update(ctx context.Context, id uint64, fields map[string]string) error {
	if id == 0 || id > math.MaxInt64 {
		return fmt.Errorf("ankidroid: update: note id %d out of range", id)
	}

	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}

	sort.Slice(names, func(i, j int) bool {
		if back := names[i] == flashcard.FieldBack; back != (names[j] == flashcard.FieldBack) {
			return !back
		}

		return names[i] < names[j]
	})

	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := a.store.UpdateField(int64(id), name, fields[name]); err != nil {
			return fmt.Errorf("ankidroid: update %s of note %d: %w", name, id, err)
		}
	}

	return nil
}
