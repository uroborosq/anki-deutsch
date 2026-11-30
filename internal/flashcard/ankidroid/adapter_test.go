package ankidroid_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"anki/internal/deckbuilder/usecase"
	"anki/internal/flashcard"
	"anki/internal/flashcard/ankidroid"
)

// compile-time assertion that the adapter satisfies the outbound port.
var _ usecase.Cards = (*ankidroid.Adapter)(nil)

// fakeStore is a programmable Store that records the calls it receives.
type fakeStore struct {
	decks   string
	notes   string
	err     error
	addID   int64
	added   []string // deck|front|back|tags
	updated []string // id:field=value
}

func (f *fakeStore) DeckNames() (string, error) { return f.decks, f.err }

func (f *fakeStore) AddNote(deck, front, back, tags string) (int64, error) {
	f.added = append(f.added, deck+"|"+front+"|"+back+"|"+tags)
	return f.addID, f.err
}

func (f *fakeStore) FindNotes(string) (string, error) { return f.notes, f.err }

func (f *fakeStore) UpdateField(noteID int64, field, value string) error {
	f.updated = append(f.updated, fmt.Sprintf("%d:%s=%s", noteID, field, value))
	return f.err
}

func TestAdd(t *testing.T) {
	store := &fakeStore{addID: 42}
	a := ankidroid.NewAdapter(store)

	id, err := a.Add(context.Background(), "DEUTSCH", flashcard.Note{
		Front: "das Haus", Back: "дом", Tags: []string{"de", "noun"},
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	if id != 42 {
		t.Fatalf("id = %d, want 42", id)
	}

	want := []string{"DEUTSCH|das Haus|дом|de noun"}
	if !reflect.DeepEqual(store.added, want) {
		t.Fatalf("added = %q, want %q", store.added, want)
	}
}

func TestAddRejectsInvalidID(t *testing.T) {
	a := ankidroid.NewAdapter(&fakeStore{addID: 0})

	if _, err := a.Add(context.Background(), "D", flashcard.Note{Front: "x"}); err == nil {
		t.Fatal("Add with bridge id 0: want error")
	}
}

func TestDecks(t *testing.T) {
	a := ankidroid.NewAdapter(&fakeStore{decks: `["DEUTSCH","Default"]`})

	got, err := a.Decks(context.Background())
	if err != nil {
		t.Fatalf("Decks: %v", err)
	}

	want := []flashcard.DeckName{"DEUTSCH", "Default"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Decks = %v, want %v", got, want)
	}
}

func TestDecksBadJSON(t *testing.T) {
	a := ankidroid.NewAdapter(&fakeStore{decks: `not json`})

	if _, err := a.Decks(context.Background()); err == nil {
		t.Fatal("Decks with malformed JSON: want error")
	}
}

func TestFindIncomplete(t *testing.T) {
	a := ankidroid.NewAdapter(&fakeStore{notes: `[
		{"id": 1, "front": "Haus", "back": "", "tags": ["de"]},
		{"id": 2, "front": "Baum", "back": "дерево", "tags": []},
		{"id": 3, "front": "gehen", "back": "  "}
	]`})

	got, err := a.FindIncomplete(context.Background(), "DEUTSCH")
	if err != nil {
		t.Fatalf("FindIncomplete: %v", err)
	}

	want := []flashcard.Note{
		{ID: 1, Front: "Haus", Back: "", Tags: []string{"de"}},
		{ID: 3, Front: "gehen", Back: "  "},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FindIncomplete = %+v, want %+v", got, want)
	}
}

func TestFindIncompleteRejectsInvalidID(t *testing.T) {
	a := ankidroid.NewAdapter(&fakeStore{notes: `[{"id": -1, "front": "x", "back": ""}]`})

	if _, err := a.FindIncomplete(context.Background(), "D"); err == nil {
		t.Fatal("FindIncomplete with negative id: want error")
	}
}

func TestUpdateSortsFields(t *testing.T) {
	store := &fakeStore{}
	a := ankidroid.NewAdapter(store)

	err := a.Update(context.Background(), 7, map[string]string{"Front": "f", "Back": "b"})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	want := []string{"7:Back=b", "7:Front=f"}
	if !reflect.DeepEqual(store.updated, want) {
		t.Fatalf("updated = %q, want %q", store.updated, want)
	}
}

func TestBridgeErrorIsWrapped(t *testing.T) {
	boom := errors.New("provider unavailable")
	a := ankidroid.NewAdapter(&fakeStore{err: boom})

	if _, err := a.Decks(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("Decks err = %v, want wrapping %v", err, boom)
	}

	if err := a.Update(context.Background(), 1, map[string]string{"Back": "x"}); !errors.Is(err, boom) {
		t.Fatalf("Update err = %v, want wrapping %v", err, boom)
	}
}

func TestCanceledContext(t *testing.T) {
	store := &fakeStore{decks: `[]`}
	a := ankidroid.NewAdapter(store)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := a.Decks(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Decks on canceled ctx = %v, want context.Canceled", err)
	}

	if err := a.Update(ctx, 1, map[string]string{"Back": "x"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Update on canceled ctx = %v, want context.Canceled", err)
	}

	if len(store.updated) != 0 {
		t.Fatalf("bridge called despite canceled ctx: %q", store.updated)
	}
}
