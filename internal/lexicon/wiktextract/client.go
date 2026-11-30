package wiktextract

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"anki/internal/lexicon"
)

// Client is an offline lexicon.Dictionary that answers lookups from a compact
// dump produced by cmd/wikt-import. The dump comes in two formats, told apart
// by the file header:
//
//   - JSONL: one JSON-encoded lexicon.Word per line; the whole set is held in
//     memory keyed by lemma.
//   - SQLite: queried on demand, nothing is loaded up front — for phones,
//     where the in-memory form costs too much heap and startup time.
type Client struct {
	exact  map[string]*lexicon.Word
	folded map[string]*lexicon.Word // lowercased fallback for casing drift

	db *sqliteStore // set instead of the maps for an SQLite dump
}

// Open opens a compact dump, SQLite or JSONL. Call Close when done.
func Open(path string) (*Client, error) {
	sqlite, err := isSQLite(path)
	if err != nil {
		return nil, fmt.Errorf("wiktextract: open dump: %w", err)
	}

	if sqlite {
		return OpenSQLite(path)
	}

	return openJSONL(path)
}

// OpenSQLite opens an SQLite dump and refuses anything else. Use it where the
// in-memory JSONL form is not acceptable (the phone), so a wrong file is an
// error rather than a slow, memory-hungry or empty dictionary.
func OpenSQLite(path string) (*Client, error) {
	sqlite, err := isSQLite(path)
	if err != nil {
		return nil, fmt.Errorf("wiktextract: open dump: %w", err)
	}

	if !sqlite {
		return nil, fmt.Errorf("wiktextract: %s is not an SQLite dictionary", path)
	}

	db, err := openSQLite(path)
	if err != nil {
		return nil, err
	}

	return &Client{db: db}, nil
}

// openJSONL loads a JSONL dump into memory. The first entry for a lemma wins.
func openJSONL(path string) (*Client, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("wiktextract: open dump: %w", err)
	}
	defer func() { _ = f.Close() }()

	c := &Client{exact: map[string]*lexicon.Word{}, folded: map[string]*lexicon.Word{}}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<20)

	for sc.Scan() {
		var w lexicon.Word
		if err := json.Unmarshal(sc.Bytes(), &w); err != nil || w.Lemma == "" {
			continue
		}

		word := w
		if _, ok := c.exact[w.Lemma]; !ok {
			c.exact[w.Lemma] = &word
		}

		fold := strings.ToLower(w.Lemma)
		if _, ok := c.folded[fold]; !ok {
			c.folded[fold] = &word
		}
	}

	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("wiktextract: read dump: %w", err)
	}

	return c, nil
}

// Len reports how many lemmas the dump holds.
func (c *Client) Len() int {
	if c.db != nil {
		return c.db.count
	}

	return len(c.exact)
}

// Close releases the dump. It is a no-op for an in-memory JSONL dump.
func (c *Client) Close() error {
	if c.db != nil {
		return c.db.close()
	}

	return nil
}

// Lookup returns the word for lemma, trying an exact match first and a
// case-insensitive fallback second (German nouns are capitalized, but cards in
// the wild often aren't). Returns lexicon.ErrNotFound when absent.
func (c *Client) Lookup(ctx context.Context, lemma string) (*lexicon.Word, error) {
	if c.db != nil {
		return c.db.find(ctx, lemma)
	}

	if w, ok := c.exact[lemma]; ok {
		return w, nil
	}

	if w, ok := c.folded[strings.ToLower(lemma)]; ok {
		return w, nil
	}

	return nil, lexicon.ErrNotFound
}
