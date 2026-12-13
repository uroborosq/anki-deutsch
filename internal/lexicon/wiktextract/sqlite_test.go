package wiktextract

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"anki/internal/lexicon"
)

// writeDict writes words into a fresh SQLite dictionary and returns its path.
func writeDict(t testing.TB, words ...*lexicon.Word) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "dict.sqlite")

	w, err := CreateSQLite(path)
	if err != nil {
		t.Fatalf("CreateSQLite: %v", err)
	}

	for _, word := range words {
		if err := w.Add(word); err != nil {
			t.Fatalf("Add %q: %v", word.Lemma, err)
		}
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Close writer: %v", err)
	}

	return path
}

// buildDict writes words into a fresh SQLite dictionary and opens it.
func buildDict(t *testing.T, words ...*lexicon.Word) *Client {
	t.Helper()

	c, err := Open(writeDict(t, words...))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	t.Cleanup(func() { _ = c.Close() })

	return c
}

func TestSQLiteLookupExact(t *testing.T) {
	obst := &lexicon.Word{
		Lemma:        "Obst",
		PartOfSpeech: lexicon.Noun,
		Gender:       lexicon.Neuter,
		Russian:      []string{"фрукты"},
		Definitions:  []string{"essbare Früchte"},
	}
	c := buildDict(t, obst)

	words, err := c.Lookup(context.Background(), "Obst")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}

	if want := []lexicon.Word{*obst}; !reflect.DeepEqual(words, want) {
		t.Errorf("Lookup = %+v, want %+v", words, want)
	}
}

func TestSQLiteLookupFoldsCase(t *testing.T) {
	c := buildDict(t, &lexicon.Word{Lemma: "Obst"}, &lexicon.Word{Lemma: "Ärger"})

	for query, want := range map[string]string{"obst": "Obst", "ÄRGER": "Ärger"} {
		words, err := c.Lookup(context.Background(), query)
		if err != nil {
			t.Errorf("Lookup %q: %v", query, err)
			continue
		}

		if len(words) != 1 || words[0].Lemma != want {
			t.Errorf("Lookup %q = %+v, want one %q", query, words, want)
		}
	}
}

func TestLookupReturnsAllEntries(t *testing.T) {
	c := buildDict(t,
		&lexicon.Word{Lemma: "See", PartOfSpeech: lexicon.Noun, Gender: lexicon.Masculine},
		&lexicon.Word{Lemma: "See", PartOfSpeech: lexicon.Noun, Gender: lexicon.Feminine},
		&lexicon.Word{Lemma: "Seele", PartOfSpeech: lexicon.Noun, Gender: lexicon.Feminine},
	)

	words, err := c.Lookup(context.Background(), "See")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}

	if len(words) != 2 {
		t.Fatalf("Lookup See = %d words, want 2: %+v", len(words), words)
	}

	if words[0].Gender != lexicon.Masculine || words[1].Gender != lexicon.Feminine {
		t.Errorf("genders = %v, %v, want masculine then feminine", words[0].Gender, words[1].Gender)
	}

	if c.Len() != 3 {
		t.Errorf("Len = %d, want 3", c.Len())
	}
}

func TestLookupIgnoresCase(t *testing.T) {
	c := buildDict(t,
		&lexicon.Word{Lemma: "Schmuck", PartOfSpeech: lexicon.Noun},
		&lexicon.Word{Lemma: "schmuck", PartOfSpeech: lexicon.Adjective},
	)

	for _, query := range []string{"schmuck", "SCHMUCK"} {
		words, err := c.Lookup(context.Background(), query)
		if err != nil {
			t.Fatalf("Lookup %q: %v", query, err)
		}

		if len(words) != 2 {
			t.Fatalf("Lookup %q = %d words, want 2", query, len(words))
		}

		if words[0].Lemma != "Schmuck" || words[1].Lemma != "schmuck" {
			t.Errorf("Lookup %q = %q, %q, want insertion order Schmuck, schmuck", query, words[0].Lemma, words[1].Lemma)
		}
	}
}

func TestLookupNotFound(t *testing.T) {
	c := buildDict(t, &lexicon.Word{Lemma: "Obst"})

	words, err := c.Lookup(context.Background(), "Nichtdawort")
	if !errors.Is(err, lexicon.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}

	if words != nil {
		t.Errorf("words = %+v, want nil", words)
	}
}

// Add stores a usefulness rank per entry: 0 a translated word, 1 an
// untranslated one, 2 a proper name.
func TestSQLiteWriterStoresRank(t *testing.T) {
	path := writeDict(t,
		&lexicon.Word{Lemma: "Haus", PartOfSpeech: lexicon.Noun, Russian: []string{"дом"}},
		&lexicon.Word{Lemma: "schnell", PartOfSpeech: lexicon.Adjective},
		&lexicon.Word{Lemma: "Schmuck", ProperName: true, Russian: []string{"Шмук"}},
	)

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	rows, err := db.Query("SELECT lemma, rank FROM words ORDER BY id")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer func() { _ = rows.Close() }()

	got := map[string]int{}

	for rows.Next() {
		var (
			lemma string
			rank  int
		)

		if err := rows.Scan(&lemma, &rank); err != nil {
			t.Fatalf("scan: %v", err)
		}

		got[lemma] = rank
	}

	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}

	if want := map[string]int{"Haus": 0, "schnell": 1, "Schmuck": 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("ranks = %v, want %v", got, want)
	}
}

func TestSQLiteLen(t *testing.T) {
	c := buildDict(t, &lexicon.Word{Lemma: "a"}, &lexicon.Word{Lemma: "b"}, &lexicon.Word{Lemma: "c"})

	if c.Len() != 3 {
		t.Errorf("Len = %d, want 3", c.Len())
	}
}

func TestSQLiteSkipsEmptyLemma(t *testing.T) {
	c := buildDict(t, &lexicon.Word{Lemma: ""}, &lexicon.Word{Lemma: "Obst"})

	if c.Len() != 1 {
		t.Errorf("Len = %d, want 1", c.Len())
	}
}

func TestSQLiteLookupHonorsContext(t *testing.T) {
	c := buildDict(t, &lexicon.Word{Lemma: "Obst"})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := c.Lookup(ctx, "Obst"); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestCreateSQLiteReplacesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dict.sqlite")

	for _, lemma := range []string{"alt", "neu"} {
		w, err := CreateSQLite(path)
		if err != nil {
			t.Fatalf("CreateSQLite: %v", err)
		}

		if err := w.Add(&lexicon.Word{Lemma: lemma}); err != nil {
			t.Fatalf("Add: %v", err)
		}

		if err := w.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
	}

	c, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = c.Close() }()

	if _, err := c.Lookup(context.Background(), "alt"); !errors.Is(err, lexicon.ErrNotFound) {
		t.Errorf("old entry survived: err = %v", err)
	}

	if c.Len() != 1 {
		t.Errorf("Len = %d, want 1", c.Len())
	}
}

// A schema-1 dictionary (one entry per lemma) and the old JSONL dump are both
// refused with a message saying what to do.
func TestOpenRejectsOldFormats(t *testing.T) {
	v1 := writeDict(t, &lexicon.Word{Lemma: "Obst"})

	db, err := sql.Open("sqlite", v1)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}

	if _, err := db.Exec("PRAGMA user_version = 1"); err != nil {
		t.Fatalf("set user_version: %v", err)
	}

	_ = db.Close()

	line, err := json.Marshal(lexicon.Word{Lemma: "Haus"})
	if err != nil {
		t.Fatal(err)
	}

	jsonl := filepath.Join(t.TempDir(), "de-compact.jsonl")
	if err := os.WriteFile(jsonl, append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ path, want string }{
		{v1, "schema version 1"},
		{jsonl, "is not an SQLite dictionary — rebuild it with: task dict"},
	} {
		for name, open := range map[string]func(string) (*Client, error){"Open": Open, "OpenSQLite": OpenSQLite} {
			c, err := open(tc.path)
			if err == nil {
				_ = c.Close()

				t.Errorf("%s(%s): want an error", name, filepath.Base(tc.path))

				continue
			}

			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("%s(%s) err = %v, want it to contain %q", name, filepath.Base(tc.path), err, tc.want)
			}
		}
	}
}

func TestOpenSQLiteReadsSQLite(t *testing.T) {
	c, err := OpenSQLite(writeDict(t, &lexicon.Word{Lemma: "Obst"}))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer func() { _ = c.Close() }()

	if _, err := c.Lookup(context.Background(), "Obst"); err != nil {
		t.Errorf("Lookup: %v", err)
	}
}

// Close must stop the background load of the spelling list and wait for it,
// whatever point the load has reached. Run with -race.
func TestCloseDuringLoad(t *testing.T) {
	words := make([]*lexicon.Word, 20000)
	for i := range words {
		words[i] = &lexicon.Word{Lemma: fmt.Sprintf("Wort%05d", i)}
	}

	path := writeDict(t, words...)

	for range 50 {
		c, err := Open(path)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}

		if err := c.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
	}
}

// The dictionary is opened by directory + file name through a URI, so names
// with URI metacharacters must reach the file system untouched.
func TestSQLiteOpensOddPaths(t *testing.T) {
	for _, name := range []string{"with space.sqlite", "q?mode=rw.sqlite", "hash#1.sqlite", "pct%20.sqlite", "ünï.sqlite"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "dir with space?x=1")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}

			path := filepath.Join(dir, name)

			w, err := CreateSQLite(path)
			if err != nil {
				t.Fatalf("CreateSQLite: %v", err)
			}

			if err := w.Add(&lexicon.Word{Lemma: "Obst"}); err != nil {
				t.Fatal(err)
			}

			if err := w.Close(); err != nil {
				t.Fatal(err)
			}

			if _, err := os.Stat(path); err != nil {
				t.Fatalf("dictionary not at the requested path: %v", err)
			}

			c, err := Open(path)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer func() { _ = c.Close() }()

			if _, err := c.Lookup(context.Background(), "Obst"); err != nil {
				t.Errorf("Lookup: %v", err)
			}
		})
	}
}
