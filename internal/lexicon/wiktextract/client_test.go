package wiktextract

import (
	"bufio"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"anki/internal/deckbuilder/usecase"
	"anki/internal/lexicon"
)

// Client must satisfy the outbound Dictionary port and the optional
// Completer capability.
var (
	_ usecase.Dictionary = (*Client)(nil)
	_ usecase.Completer  = (*Client)(nil)
)

// writeFixtureDict builds an SQLite dictionary from the raw kaikki fixtures,
// mirroring what cmd/wikt-import produces.
func writeFixtureDict(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "dict.sqlite")

	w, err := CreateSQLite(out)
	if err != nil {
		t.Fatalf("CreateSQLite: %v", err)
	}

	for _, fixture := range []string{"haus.jsonl", "lernen.jsonl", "schnell.jsonl", "obst.jsonl"} {
		rf, err := os.Open(filepath.Join("testdata", fixture))
		if err != nil {
			t.Fatalf("open %s: %v", fixture, err)
		}

		sc := bufio.NewScanner(rf)
		sc.Buffer(make([]byte, 0, 1<<20), 1<<24)

		for sc.Scan() {
			if word, ok := ParseEntry(sc.Bytes()); ok {
				if err := w.Add(word); err != nil {
					t.Fatalf("Add: %v", err)
				}
			}
		}

		_ = rf.Close()
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Close writer: %v", err)
	}

	return out
}

func TestClientLookup(t *testing.T) {
	c, err := Open(writeFixtureDict(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = c.Close() }()

	if c.Len() == 0 {
		t.Fatal("no entries")
	}

	words, err := c.Lookup(context.Background(), "Haus")
	if err != nil {
		t.Fatalf("Lookup Haus: %v", err)
	}

	w := &words[0]

	if w.Plural != "Häuser" {
		t.Errorf("Plural = %q, want Häuser", w.Plural)
	}

	// Case-insensitive: lowercase "haus" still resolves.
	if _, err := c.Lookup(context.Background(), "haus"); err != nil {
		t.Errorf("folded Lookup haus: %v", err)
	}

	if _, err := c.Lookup(context.Background(), "Nichtdawort"); !errors.Is(err, lexicon.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}
