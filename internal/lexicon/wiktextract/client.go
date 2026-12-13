package wiktextract

import (
	"context"
	"fmt"

	"anki/internal/lexicon"
)

// Client is an offline lexicon.Dictionary that answers lookups and typing
// suggestions from the SQLite dictionary built by cmd/wikt-import. Entries are
// queried on demand; only the list of spellings is held in memory, loaded in
// the background for near-miss suggestions (see Complete).
type Client struct {
	db *sqliteStore

	cancel context.CancelFunc // stops the spelling-list load
	done   chan struct{}      // closed when the load goroutine has returned
	loaded chan struct{}      // closed once spellings is set; never closed if the load fails
	// spellings is written once by the load goroutine before loaded is
	// closed, and only read after loaded is closed.
	spellings []spelling
	loadErr   error // why the load failed; written before done is closed
}

// Open opens an SQLite dictionary and refuses anything else: the old JSONL
// dump is rejected with the command that rebuilds the dictionary from the raw
// dump (an old JSONL has one entry per lemma, so converting it would lose the
// homographs). Call Close when done.
func Open(path string) (*Client, error) {
	sqlite, err := isSQLite(path)
	if err != nil {
		return nil, fmt.Errorf("wiktextract: open dictionary: %w", err)
	}

	if !sqlite {
		return nil, fmt.Errorf("wiktextract: %s is not an SQLite dictionary — rebuild it with: task dict", path)
	}

	db, err := openSQLite(path)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{db: db, cancel: cancel, done: make(chan struct{}), loaded: make(chan struct{})}

	go c.load(ctx)

	return c, nil
}

// OpenSQLite is Open; it is kept for callers that name the format.
func OpenSQLite(path string) (*Client, error) { return Open(path) }

// Len reports how many entries the dictionary holds.
func (c *Client) Len() int { return c.db.count }

// Close stops the background load, waits for it, and releases the dictionary.
// It also reports a failed spelling-list load; an error closing the
// dictionary takes precedence.
func (c *Client) Close() error {
	c.cancel()
	<-c.done

	if err := c.db.close(); err != nil {
		return err
	}

	if c.loadErr != nil {
		return fmt.Errorf("wiktextract: load spellings: %w", c.loadErr)
	}

	return nil
}

// Lookup returns every entry spelled lemma, ignoring case (German nouns are
// capitalized, but cards in the wild often aren't), in dump order. Returns
// lexicon.ErrNotFound when there is none.
func (c *Client) Lookup(ctx context.Context, lemma string) ([]lexicon.Word, error) {
	return c.db.find(ctx, lemma)
}
