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
// layout or the JSON in words.data changes incompatibly. Version 1 kept one
// entry per lemma; version 2 keeps every entry of the dump.
const schemaVersion = 2

// sqliteMagic is the header every SQLite 3 database file starts with.
const sqliteMagic = "SQLite format 3\x00"

// The dictionary is one table with a row per dump entry, so a spelling with
// several words (der See, die See) has several rows. data holds the JSON of a
// lexicon.Word. folded is the lowercased lemma, computed in Go: SQLite's own
// lower() only folds ASCII and would miss Ä/Ö/Ü. rank is the entry's
// usefulness as a suggestion (see entryRank). The folded index serves both
// the case-insensitive lookup and the prefix range of completions.
const schema = `
CREATE TABLE words (
	id     INTEGER PRIMARY KEY,
	lemma  TEXT NOT NULL,
	folded TEXT NOT NULL,
	rank   INTEGER NOT NULL,
	data   TEXT NOT NULL
);
CREATE INDEX words_folded ON words (folded, id);
`

// lookupQuery returns every entry spelled like the query, ignoring case, in
// dump order.
const lookupQuery = `SELECT data FROM words WHERE folded = ? ORDER BY id`

// prefixQuery lists the spellings that start with ?1, with the best rank of
// their entries: the range [?1, ?2) of the folded index, where ?2 is ?1 with
// its last rune incremented. A range rather than LIKE/GLOB, so % _ * in typed
// text are plain characters. The spellings equal to ?1 come first, then the
// completions in suggestion order: rank, length (in characters, not bytes),
// folded spelling, spelling.
const prefixQuery = `
SELECT lemma, folded, MIN(rank) AS best FROM words
WHERE folded >= ?1 AND folded < ?2
GROUP BY lemma, folded
ORDER BY folded <> ?1, best, length(folded), folded, lemma`

// entriesQuery returns the entries of one exact spelling in dump order. The
// folded condition is implied by the lemma; it lets the query use the index.
const entriesQuery = `SELECT data FROM words WHERE folded = ?1 AND lemma = ?2 ORDER BY id`

// spellingsQuery lists every distinct spelling with the best rank of its
// entries, for the near-miss scan.
const spellingsQuery = `SELECT lemma, folded, MIN(rank) FROM words GROUP BY lemma, folded`

// Entry ranks: how useful an entry is as a suggestion, lower is better. A
// spelling ranks as its best entry.
const (
	rankTranslated   = 0 // ordinary word with a Russian translation
	rankUntranslated = 1 // ordinary word without one
	rankProperName   = 2 // surname, toponym
)

// entryRank ranks a word for suggestions.
func entryRank(w *lexicon.Word) int {
	switch {
	case w.ProperName:
		return rankProperName
	case len(w.Russian) > 0:
		return rankTranslated
	default:
		return rankUntranslated
	}
}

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

	insert, err := tx.Prepare("INSERT INTO words (lemma, folded, rank, data) VALUES (?, ?, ?, ?)")
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	w.tx, w.insert = tx, insert

	return nil
}

// Add stores word as a new entry, also when its lemma is already stored (a
// homograph). A word without a lemma is skipped.
func (w *SQLiteWriter) Add(word *lexicon.Word) error {
	if word == nil || word.Lemma == "" {
		return nil
	}

	data, err := json.Marshal(word)
	if err != nil {
		return fmt.Errorf("wiktextract: encode %q: %w", word.Lemma, err)
	}

	if _, err := w.insert.Exec(word.Lemma, strings.ToLower(word.Lemma), entryRank(word), string(data)); err != nil {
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

// sqliteStore answers queries from an SQLite dictionary without loading it.
// Its statements are safe for concurrent use.
type sqliteStore struct {
	db      *sql.DB
	fs      *vfs.FS
	lookup  *sql.Stmt
	prefix  *sql.Stmt
	entries *sql.Stmt
	count   int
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

	// Sorts too big for the page cache (grouping every spelling, the
	// GROUP BY/ORDER BY of a short prefix) spill into temp files, which this VFS
	// cannot create ("disk I/O error"); keep them in memory instead.
	params := url.Values{"vfs": {name}, "_pragma": {"temp_store(memory)"}}

	db, err := sql.Open("sqlite", sqliteDSN(filepath.Base(abs), params))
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

	for _, p := range []struct {
		stmt  **sql.Stmt
		query string
	}{{&s.lookup, lookupQuery}, {&s.prefix, prefixQuery}, {&s.entries, entriesQuery}} {
		stmt, err := s.db.Prepare(p.query)
		if err != nil {
			return err
		}

		*p.stmt = stmt
	}

	return nil
}

// find returns every entry spelled lemma, ignoring case, in dump order, or
// lexicon.ErrNotFound.
func (s *sqliteStore) find(ctx context.Context, lemma string) ([]lexicon.Word, error) {
	words, err := queryWords(ctx, s.lookup, "lookup", lemma, strings.ToLower(lemma))
	if err != nil {
		return nil, err
	}

	if len(words) == 0 {
		return nil, lexicon.ErrNotFound
	}

	return words, nil
}

// spelling returns the entries of one exact spelling in dump order.
func (s *sqliteStore) spelling(ctx context.Context, lemma, folded string) ([]lexicon.Word, error) {
	return queryWords(ctx, s.entries, "complete", lemma, folded, lemma)
}

// queryWords runs a query selecting words.data and decodes the rows. op and
// lemma only label errors.
func queryWords(ctx context.Context, stmt *sql.Stmt, op, lemma string, args ...any) ([]lexicon.Word, error) {
	rows, err := stmt.QueryContext(ctx, args...)
	if err != nil {
		return nil, queryErr(ctx, op, lemma, err)
	}
	defer func() { _ = rows.Close() }()

	var words []lexicon.Word

	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, queryErr(ctx, op, lemma, err)
		}

		var w lexicon.Word
		if err := json.Unmarshal([]byte(data), &w); err != nil {
			return nil, fmt.Errorf("wiktextract: decode %q: %w", lemma, err)
		}

		words = append(words, w)
	}

	if err := rows.Err(); err != nil {
		return nil, queryErr(ctx, op, lemma, err)
	}

	return words, nil
}

// queryErr reports a cancelled context as itself rather than as the driver's
// interrupt error. op names the operation ("lookup", "complete").
func queryErr(ctx context.Context, op, text string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}

	return fmt.Errorf("wiktextract: %s %q: %w", op, text, err)
}

func (s *sqliteStore) close() error {
	for _, stmt := range []*sql.Stmt{s.lookup, s.prefix, s.entries} {
		if stmt != nil {
			_ = stmt.Close()
		}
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
