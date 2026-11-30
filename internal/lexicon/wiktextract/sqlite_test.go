package wiktextract

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"anki/internal/lexicon"
)

// buildSQLite writes words into a fresh SQLite dictionary and opens it.
func buildSQLite(t *testing.T, words ...*lexicon.Word) *Client {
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

	c, err := Open(path)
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
	c := buildSQLite(t, obst)

	got, err := c.Lookup(context.Background(), "Obst")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}

	if !reflect.DeepEqual(got, obst) {
		t.Errorf("Lookup = %+v, want %+v", got, obst)
	}
}

func TestSQLiteLookupFoldsCase(t *testing.T) {
	c := buildSQLite(t, &lexicon.Word{Lemma: "Obst"}, &lexicon.Word{Lemma: "Ärger"})

	for query, want := range map[string]string{"obst": "Obst", "ÄRGER": "Ärger"} {
		got, err := c.Lookup(context.Background(), query)
		if err != nil {
			t.Errorf("Lookup %q: %v", query, err)
			continue
		}

		if got.Lemma != want {
			t.Errorf("Lookup %q = %q, want %q", query, got.Lemma, want)
		}
	}
}

func TestSQLiteExactBeatsFolded(t *testing.T) {
	c := buildSQLite(t,
		&lexicon.Word{Lemma: "Morgen", PartOfSpeech: lexicon.Noun},
		&lexicon.Word{Lemma: "morgen", PartOfSpeech: lexicon.Unknown},
	)

	for _, lemma := range []string{"Morgen", "morgen"} {
		got, err := c.Lookup(context.Background(), lemma)
		if err != nil {
			t.Fatalf("Lookup %q: %v", lemma, err)
		}

		if got.Lemma != lemma {
			t.Errorf("Lookup %q = %q", lemma, got.Lemma)
		}
	}

	// Neither casing matches exactly: the first entry stored wins.
	got, err := c.Lookup(context.Background(), "MORGEN")
	if err != nil {
		t.Fatalf("Lookup MORGEN: %v", err)
	}

	if got.Lemma != "Morgen" {
		t.Errorf("Lookup MORGEN = %q, want Morgen", got.Lemma)
	}
}

func TestSQLiteFirstEntryWins(t *testing.T) {
	c := buildSQLite(t,
		&lexicon.Word{Lemma: "Bank", Plural: "Bänke"},
		&lexicon.Word{Lemma: "Bank", Plural: "Banken"},
	)

	got, err := c.Lookup(context.Background(), "Bank")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}

	if got.Plural != "Bänke" {
		t.Errorf("Plural = %q, want Bänke", got.Plural)
	}

	if c.Len() != 1 {
		t.Errorf("Len = %d, want 1", c.Len())
	}
}

func TestSQLiteNotFound(t *testing.T) {
	c := buildSQLite(t, &lexicon.Word{Lemma: "Obst"})

	if _, err := c.Lookup(context.Background(), "Nichtdawort"); !errors.Is(err, lexicon.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestSQLiteLen(t *testing.T) {
	c := buildSQLite(t, &lexicon.Word{Lemma: "a"}, &lexicon.Word{Lemma: "b"}, &lexicon.Word{Lemma: "c"})

	if c.Len() != 3 {
		t.Errorf("Len = %d, want 3", c.Len())
	}
}

func TestSQLiteSkipsEmptyLemma(t *testing.T) {
	c := buildSQLite(t, &lexicon.Word{Lemma: ""}, &lexicon.Word{Lemma: "Obst"})

	if c.Len() != 1 {
		t.Errorf("Len = %d, want 1", c.Len())
	}
}

func TestSQLiteLookupHonorsContext(t *testing.T) {
	c := buildSQLite(t, &lexicon.Word{Lemma: "Obst"})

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

func TestOpenRejectsUnknownSchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dict.sqlite")

	w, err := CreateSQLite(path)
	if err != nil {
		t.Fatalf("CreateSQLite: %v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}

	if _, err := db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatalf("set user_version: %v", err)
	}

	_ = db.Close()

	_, err = Open(path)
	if err == nil || !strings.Contains(err.Error(), "99") {
		t.Errorf("Open err = %v, want a schema version error naming 99", err)
	}
}

func TestOpenStillReadsJSONL(t *testing.T) {
	c, err := Open(writeCompact(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	if _, err := c.Lookup(context.Background(), "Haus"); err != nil {
		t.Errorf("Lookup Haus: %v", err)
	}

	if err := c.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
}

func TestOpenSQLiteRejectsJSONL(t *testing.T) {
	if _, err := OpenSQLite(writeCompact(t)); err == nil {
		t.Fatal("OpenSQLite of a JSONL dump: want an error")
	}
}

func TestOpenSQLiteReadsSQLite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dict.sqlite")

	w, err := CreateSQLite(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := w.Add(&lexicon.Word{Lemma: "Obst"}); err != nil {
		t.Fatal(err)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	c, err := OpenSQLite(path)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer func() { _ = c.Close() }()

	if _, err := c.Lookup(context.Background(), "Obst"); err != nil {
		t.Errorf("Lookup: %v", err)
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
