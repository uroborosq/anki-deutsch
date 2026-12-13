package ankidroid_test

import (
	"context"
	"encoding/json"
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
	added   []string // deck|front|back|translation|tags
	types   []string // the noteType JSON of each AddNote
	updated []string // id:field=value
}

func (f *fakeStore) DeckNames() (string, error) { return f.decks, f.err }

func (f *fakeStore) AddNote(deck, noteType, front, back, translation, tags string) (int64, error) {
	f.added = append(f.added, deck+"|"+front+"|"+back+"|"+translation+"|"+tags)
	f.types = append(f.types, noteType)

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
		Front: "das Haus", Back: "дом\nPlural: die Häuser", Translation: "дом", Tags: []string{"de", "noun"},
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	if id != 42 {
		t.Fatalf("id = %d, want 42", id)
	}

	want := []string{"DEUTSCH|das Haus|дом\nPlural: die Häuser|дом|de noun"}
	if !reflect.DeepEqual(store.added, want) {
		t.Fatalf("added = %q, want %q", store.added, want)
	}
}

// The note type is defined once, in Go; Kotlin gets it with every add and
// creates it in AnkiDroid when it is missing.
func TestAddPassesNoteType(t *testing.T) {
	store := &fakeStore{addID: 42}
	a := ankidroid.NewAdapter(store)

	if _, err := a.Add(context.Background(), "DEUTSCH", flashcard.Note{Front: "das Haus"}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	var got struct {
		Name      string   `json:"name"`
		Fields    []string `json:"fields"`
		Templates []struct {
			Name     string `json:"name"`
			Question string `json:"question"`
			Answer   string `json:"answer"`
		} `json:"templates"`
		CSS string `json:"css"`
	}
	if err := json.Unmarshal([]byte(store.types[0]), &got); err != nil {
		t.Fatalf("noteType is not JSON: %v\n%s", err, store.types[0])
	}

	want := flashcard.DefaultNoteType()
	if got.Name != want.Name || !reflect.DeepEqual(got.Fields, want.Fields) || got.CSS != want.CSS {
		t.Errorf("noteType = %+v, want %+v", got, want)
	}

	if len(got.Templates) != len(want.Templates) {
		t.Fatalf("got %d templates, want %d", len(got.Templates), len(want.Templates))
	}

	for i, tm := range want.Templates {
		if g := got.Templates[i]; g.Name != tm.Name || g.Question != tm.Question || g.Answer != tm.Answer {
			t.Errorf("template %d = %+v, want %+v", i, g, tm)
		}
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
		{"id": 1, "front": "Haus", "back": "", "translation": "моё", "tags": ["de"]},
		{"id": 2, "front": "Baum", "back": "дерево", "tags": []},
		{"id": 3, "front": "gehen", "back": "  "}
	]`})

	got, err := a.FindIncomplete(context.Background(), "DEUTSCH")
	if err != nil {
		t.Fatalf("FindIncomplete: %v", err)
	}

	want := []flashcard.Note{
		{ID: 1, Front: "Haus", Back: "", Translation: "моё", Tags: []string{"de"}},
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

// A note counts as incomplete while its Back is blank, so Back goes last: if
// an earlier field fails, the note stays incomplete and the next scan picks it
// up again instead of leaving it without its reverse card for good.
func TestUpdateWritesBackLast(t *testing.T) {
	store := &fakeStore{}
	a := ankidroid.NewAdapter(store)

	err := a.Update(context.Background(), 7, map[string]string{"Back": "b", "Translation": "t", "Front": "f"})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	want := []string{"7:Front=f", "7:Translation=t", "7:Back=b"}
	if !reflect.DeepEqual(store.updated, want) {
		t.Fatalf("updated = %q, want %q", store.updated, want)
	}
}

func TestUpdateSortsFields(t *testing.T) {
	store := &fakeStore{}
	a := ankidroid.NewAdapter(store)

	err := a.Update(context.Background(), 7, map[string]string{"Front": "f", "Extra": "e"})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	want := []string{"7:Extra=e", "7:Front=f"}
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
