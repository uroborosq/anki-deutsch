package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"anki/internal/deckbuilder/usecase/usecasetest"
	"anki/internal/lexicon"
	"anki/internal/lexicon/wiktextract"
)

// memBridge is an in-memory AnkiDroid stand-in implementing Bridge.
type memBridge struct {
	decks   []string
	notes   map[int64][2]string // id -> front, back
	tags    map[int64]string
	nextID  int64
	updates []string
	failIDs map[int64]bool // UpdateField fails for these ids
}

func newMemBridge() *memBridge {
	return &memBridge{
		decks:   []string{"DEUTSCH", "Default"},
		notes:   map[int64][2]string{},
		tags:    map[int64]string{},
		nextID:  100,
		failIDs: map[int64]bool{},
	}
}

func (b *memBridge) DeckNames() (string, error) {
	raw, err := json.Marshal(b.decks)
	return string(raw), err
}

func (b *memBridge) AddNote(_, front, back, tags string) (int64, error) {
	b.nextID++
	b.notes[b.nextID] = [2]string{front, back}
	b.tags[b.nextID] = tags

	return b.nextID, nil
}

func (b *memBridge) FindNotes(string) (string, error) {
	type dto struct {
		ID    int64  `json:"id"`
		Front string `json:"front"`
		Back  string `json:"back"`
	}

	var out []dto
	for id, fb := range b.notes {
		out = append(out, dto{ID: id, Front: fb[0], Back: fb[1]})
	}

	raw, err := json.Marshal(out)

	return string(raw), err
}

func (b *memBridge) UpdateField(noteID int64, field, value string) error {
	if b.failIDs[noteID] {
		return errors.New("provider rejected update")
	}

	fb := b.notes[noteID]
	if field == "Back" {
		fb[1] = value
	}

	b.notes[noteID] = fb
	b.updates = append(b.updates, field)

	return nil
}

// dict knows only "Haus" (neuter noun).
var dict = usecasetest.FakeDictionary{
	LookupFunc: func(_ context.Context, lemma string) (*lexicon.Word, error) {
		if lemma != "Haus" {
			return nil, lexicon.ErrNotFound
		}

		return &lexicon.Word{
			Lemma: "Haus", PartOfSpeech: lexicon.Noun, Gender: lexicon.Neuter,
			Plural: "Häuser", Russian: []string{"дом"},
		}, nil
	},
}

func TestNewAppRejectsNilBridge(t *testing.T) {
	if _, err := NewApp(nil, ""); err == nil {
		t.Fatal("NewApp(nil): want error")
	}
}

func TestNewAppPicksDictionary(t *testing.T) {
	app, err := NewApp(newMemBridge(), filepath.Join(t.TempDir(), "missing.jsonl"))
	if err != nil {
		t.Fatalf("NewApp with missing dump: %v", err)
	}

	if app.Offline() {
		t.Fatal("missing dump: want live (online) dictionary")
	}

	dump := filepath.Join(t.TempDir(), "de.sqlite")

	w, err := wiktextract.CreateSQLite(dump)
	if err != nil {
		t.Fatal(err)
	}

	if err := w.Add(&lexicon.Word{Lemma: "Haus", PartOfSpeech: lexicon.Noun, Gender: lexicon.Neuter}); err != nil {
		t.Fatal(err)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	app, err = NewApp(newMemBridge(), dump)
	if err != nil {
		t.Fatalf("NewApp with dump: %v", err)
	}

	if !app.Offline() {
		t.Fatal("present dump: want offline dictionary")
	}

	n, err := app.Preview("Haus")
	if err != nil || n == nil {
		t.Fatalf("Preview from offline dump = %v, %v", n, err)
	}
}

// A dictionary file that is present but unusable (a broken download, a dump
// from another schema version, a JSONL dump) must not stop the app from
// starting: it falls back to the live dictionary, from where the user can
// download a good one.
func TestNewAppFallsBackWhenDictionaryIsUnusable(t *testing.T) {
	line, err := json.Marshal(lexicon.Word{Lemma: "Haus"})
	if err != nil {
		t.Fatal(err)
	}

	for name, content := range map[string][]byte{
		"garbage": []byte("<html>404</html>"),
		"empty":   {},
		"jsonl":   append(line, '\n'),
	} {
		t.Run(name, func(t *testing.T) {
			dump := filepath.Join(t.TempDir(), "de.sqlite")
			if err := os.WriteFile(dump, content, 0o600); err != nil {
				t.Fatal(err)
			}

			app, err := NewApp(newMemBridge(), dump)
			if err != nil {
				t.Fatalf("NewApp: %v", err)
			}

			if app.Offline() {
				t.Fatal("unusable dump: want the live dictionary")
			}
		})
	}
}

// Close must release the dictionary file: Kotlin rebuilds the App after a
// dictionary download or a retry, and each abandoned App would otherwise keep
// an SQLite handle open for the life of the process.
func TestCloseReleasesTheDictionary(t *testing.T) {
	dump := filepath.Join(t.TempDir(), "de.sqlite")

	w, err := wiktextract.CreateSQLite(dump)
	if err != nil {
		t.Fatal(err)
	}

	if err := w.Add(&lexicon.Word{Lemma: "Haus", PartOfSpeech: lexicon.Noun, Gender: lexicon.Neuter}); err != nil {
		t.Fatal(err)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	app, err := NewApp(newMemBridge(), dump)
	if err != nil {
		t.Fatal(err)
	}

	if err := app.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if n, err := app.Preview("Haus"); err == nil {
		t.Fatalf("Preview after Close = %v, want an error: the dictionary is still open", n)
	}

	if err := app.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestCloseWithLiveDictionary(t *testing.T) {
	app, err := NewApp(newMemBridge(), "")
	if err != nil {
		t.Fatal(err)
	}

	if err := app.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestDecks(t *testing.T) {
	app := wire(dict, newMemBridge(), true)

	list, err := app.Decks()
	if err != nil {
		t.Fatalf("Decks: %v", err)
	}

	got := []string{}
	for i := range list.Len() {
		got = append(got, list.Get(i))
	}

	if want := []string{"DEUTSCH", "Default"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Decks = %v, want %v", got, want)
	}

	if list.Get(-1) != "" || list.Get(2) != "" {
		t.Fatal("out-of-range Get must return empty string")
	}
}

func TestPreviewAndAdd(t *testing.T) {
	bridge := newMemBridge()
	app := wire(dict, bridge, true)

	n, err := app.Preview("das Haus")
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}

	if n == nil || !strings.Contains(n.Front, "Haus") || n.Back == "" {
		t.Fatalf("Preview = %+v, want a filled card for Haus", n)
	}

	n.Tags = "de  noun"

	id, err := app.Add("DEUTSCH", n)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	if bridge.notes[id][0] != n.Front || bridge.tags[id] != "de noun" {
		t.Fatalf("stored note %q tags %q, want front %q tags %q", bridge.notes[id], bridge.tags[id], n.Front, "de noun")
	}
}

func TestPreviewNotFoundIsNil(t *testing.T) {
	app := wire(dict, newMemBridge(), true)

	n, err := app.Preview("Quatschwort")
	if err != nil || n != nil {
		t.Fatalf("Preview(unknown) = %v, %v; want nil, nil", n, err)
	}
}

func TestAddNilNote(t *testing.T) {
	app := wire(dict, newMemBridge(), true)

	if _, err := app.Add("DEUTSCH", nil); err == nil {
		t.Fatal("Add(nil): want error")
	}
}

func TestScanAndApply(t *testing.T) {
	bridge := newMemBridge()
	bridge.notes[1] = [2]string{"Haus", ""}
	bridge.notes[2] = [2]string{"Quatsch", ""}
	bridge.notes[3] = [2]string{"Baum", "дерево"}

	app := wire(dict, bridge, true)

	scan, err := app.Scan("DEUTSCH")
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}

	if scan.Len() != 2 {
		t.Fatalf("Scan.Len = %d, want 2 incomplete notes", scan.Len())
	}

	var found, skipped *Suggestion

	for i := range scan.Len() {
		s := scan.Get(i)
		if s.Skipped {
			skipped = s
		} else {
			found = s
		}
	}

	if found == nil || found.NoteID != 1 || !found.Selected || found.Preview == "" {
		t.Fatalf("fillable suggestion = %+v, want note 1, preselected, with preview", found)
	}

	if skipped == nil || skipped.NoteID != 2 || skipped.Selected || skipped.Reason == "" {
		t.Fatalf("skipped suggestion = %+v, want note 2, unselected, with reason", skipped)
	}

	res, err := app.Apply(scan)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if res.Updated != 1 || res.Failed != 0 {
		t.Fatalf("Apply = %+v, want 1 updated, 0 failed", res)
	}

	if bridge.notes[1][1] != found.Preview {
		t.Fatalf("note 1 back = %q, want %q", bridge.notes[1][1], found.Preview)
	}
}

func TestApplyHonorsDeselection(t *testing.T) {
	bridge := newMemBridge()
	bridge.notes[1] = [2]string{"Haus", ""}

	app := wire(dict, bridge, true)

	scan, err := app.Scan("DEUTSCH")
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}

	scan.Get(0).Selected = false // edits through Get must stick

	res, err := app.Apply(scan)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if res.Updated != 0 || len(bridge.updates) != 0 {
		t.Fatalf("deselected suggestion was applied: %+v, updates %q", res, bridge.updates)
	}
}

func TestApplyCountsFailures(t *testing.T) {
	bridge := newMemBridge()
	bridge.notes[1] = [2]string{"Haus", ""}
	bridge.failIDs[1] = true

	app := wire(dict, bridge, true)

	scan, err := app.Scan("DEUTSCH")
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}

	res, err := app.Apply(scan)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if res.Updated != 0 || res.Failed != 1 {
		t.Fatalf("Apply = %+v, want 0 updated, 1 failed", res)
	}
}

func TestApplyNilScan(t *testing.T) {
	app := wire(dict, newMemBridge(), true)

	if _, err := app.Apply(nil); err == nil {
		t.Fatal("Apply(nil): want error")
	}
}
