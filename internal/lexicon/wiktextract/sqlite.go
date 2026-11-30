package wiktextract

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // pure-Go driver: no cgo on desktop, cross-compiles for Android
	"modernc.org/sqlite/vfs"

	"anki/internal/lexicon"
)

// schemaVersion is stored in PRAGMA user_version; bump it when the table
// layout or the JSON in words.data changes incompatibly.
const schemaVersion = 1

// sqliteMagic is the header every SQLite 3 database file starts with.
const sqliteMagic = "SQLite format 3\x00"

// The dictionary is one table. data holds the JSON of a lexicon.Word (the same
// encoding as a line of the JSONL dump). folded is the lowercased lemma,
// computed in Go: SQLite's own lower() only folds ASCII and would miss Ä/Ö/Ü.
const schema = `
CREATE TABLE words (
	id     INTEGER PRIMARY KEY,
	lemma  TEXT NOT NULL UNIQUE,
	folded TEXT NOT NULL,
	data   TEXT NOT NULL
);
CREATE INDEX words_folded ON words (folded, id);
`

// One query serves both the exact match and the case-insensitive fallback; an
// exact match sorts first, then the earliest entry (the first one wins, as in
// the in-memory client).
const lookupQuery = `
SELECT data FROM words
WHERE lemma = ?1 OR folded = ?2
ORDER BY lemma = ?1 DESC, id
LIMIT 1`

// SQLiteWriter builds an SQLite dictionary. The file is complete only after
// Close.
type SQLiteWriter struct {
	db     *sql.DB
	tx     *sql.Tx
	insert *sql.Stmt
}

// CreateSQLite starts a new dictionary at path, replacing an existing file.
func CreateSQLite(path string) (*SQLiteWriter, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("wiktextract: replace %s: %w", path, err)
	}

	db, err := sql.Open("sqlite", sqliteDSN(path, nil))
	if err != nil {
		return nil, fmt.Errorf("wiktextract: create sqlite: %w", err)
	}

	// The writer keeps one transaction open for the whole import.
	db.SetMaxOpenConns(1)

	w := &SQLiteWriter{db: db}
	if err := w.begin(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("wiktextract: create sqlite: %w", err)
	}

	return w, nil
}

func (w *SQLiteWriter) begin() error {
	if _, err := w.db.Exec(schema + fmt.Sprintf("PRAGMA user_version = %d;", schemaVersion)); err != nil {
		return err
	}

	tx, err := w.db.Begin()
	if err != nil {
		return err
	}

	insert, err := tx.Prepare("INSERT OR IGNORE INTO words (lemma, folded, data) VALUES (?, ?, ?)")
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	w.tx, w.insert = tx, insert

	return nil
}

// Add stores word. The first entry for a lemma wins; a word without a lemma
// is skipped.
func (w *SQLiteWriter) Add(word *lexicon.Word) error {
	if word == nil || word.Lemma == "" {
		return nil
	}

	data, err := json.Marshal(word)
	if err != nil {
		return fmt.Errorf("wiktextract: encode %q: %w", word.Lemma, err)
	}

	if _, err := w.insert.Exec(word.Lemma, strings.ToLower(word.Lemma), string(data)); err != nil {
		return fmt.Errorf("wiktextract: store %q: %w", word.Lemma, err)
	}

	return nil
}

// Close commits the dictionary and closes the file.
func (w *SQLiteWriter) Close() error {
	_ = w.insert.Close()

	err := w.tx.Commit()
	if cerr := w.db.Close(); err == nil {
		err = cerr
	}

	if err != nil {
		return fmt.Errorf("wiktextract: finish sqlite: %w", err)
	}

	return nil
}

// sqliteStore answers lookups from an SQLite dictionary without loading it.
type sqliteStore struct {
	db     *sql.DB
	fs     *vfs.FS
	lookup *sql.Stmt
	count  int
}

// openSQLite opens the dictionary read-only through the driver's fs.FS-backed
// VFS instead of SQLite's own Unix file layer.
//
// That is not a nicety: the driver's Unix layer issues raw Linux system calls
// (lstat, open, ...) that Android's seccomp filter forbids on some ABIs, and
// the process is killed with SIGSYS the moment the dictionary is opened (seen
// on x86_64). Through this VFS every file access goes via Go's os package,
// which only uses calls Android allows. It is also strictly read-only: no
// locks and no journal files next to the dictionary.
func openSQLite(path string) (*sqliteStore, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("wiktextract: open sqlite: %w", err)
	}

	name, fsys, err := vfs.New(os.DirFS(filepath.Dir(abs)))
	if err != nil {
		return nil, fmt.Errorf("wiktextract: open sqlite: %w", err)
	}

	db, err := sql.Open("sqlite", sqliteDSN(filepath.Base(abs), url.Values{"vfs": {name}}))
	if err != nil {
		_ = fsys.Close()
		return nil, fmt.Errorf("wiktextract: open sqlite: %w", err)
	}

	s := &sqliteStore{db: db, fs: fsys}
	if err := s.init(); err != nil {
		_ = s.close()
		return nil, fmt.Errorf("wiktextract: open sqlite %s: %w", path, err)
	}

	return s, nil
}

func (s *sqliteStore) init() error {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}

	if version != schemaVersion {
		return fmt.Errorf("dictionary schema version %d, this build reads version %d — rebuild it with cmd/wikt-import",
			version, schemaVersion)
	}

	if err := s.db.QueryRow("SELECT count(*) FROM words").Scan(&s.count); err != nil {
		return err
	}

	lookup, err := s.db.Prepare(lookupQuery)
	if err != nil {
		return err
	}

	s.lookup = lookup

	return nil
}

func (s *sqliteStore) find(ctx context.Context, lemma string) (*lexicon.Word, error) {
	var data string

	err := s.lookup.QueryRowContext(ctx, lemma, strings.ToLower(lemma)).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, lexicon.ErrNotFound
	}

	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}

		return nil, fmt.Errorf("wiktextract: lookup %q: %w", lemma, err)
	}

	var w lexicon.Word
	if err := json.Unmarshal([]byte(data), &w); err != nil {
		return nil, fmt.Errorf("wiktextract: decode %q: %w", lemma, err)
	}

	return &w, nil
}

func (s *sqliteStore) close() error {
	if s.lookup != nil {
		_ = s.lookup.Close()
	}

	err := s.db.Close()
	if cerr := s.fs.Close(); err == nil {
		err = cerr
	}

	return err
}

// sqliteDSN builds a URI filename, so paths with '?' or '#' survive.
func sqliteDSN(path string, query url.Values) string {
	u := url.URL{Scheme: "file", Opaque: (&url.URL{Path: path}).EscapedPath(), RawQuery: query.Encode()}
	return u.String()
}

// isSQLite reports whether the file at path starts with the SQLite header.
func isSQLite(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()

	header := make([]byte, len(sqliteMagic))
	n, _ := f.Read(header)

	return string(header[:n]) == sqliteMagic, nil
}
