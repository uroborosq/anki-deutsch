// Package mobile is the Android composition root and the gomobile-bindable
// facade over the deckbuilder use cases. It is the Android counterpart of
// cmd/anki plus internal/tui: Kotlin (Jetpack Compose) drives it the way the
// TUI drives usecase.Service.
//
// Build the Android library with `task mobile:aar` (gomobile bind). Everything
// exported here must stay within gomobile's type subset: signed ints, floats,
// bool, string, []byte, pointers to exported structs whose exported fields use
// those types, interfaces, and at most (value, error) results. That is why
// collections are Len/Get wrappers, IDs are int64 and tags are a
// space-separated string. Run `task mobile:check` after changing the API — it
// runs gobind, which reports anything that would not bind.
//
// All calls block (network lookups, ContentProvider round trips), so Kotlin
// must call them off the main thread, e.g. on Dispatchers.IO.
package mobile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"anki/internal/deckbuilder"
	"anki/internal/deckbuilder/usecase"
	"anki/internal/flashcard"
	"anki/internal/flashcard/ankidroid"
	"anki/internal/lexicon"
	"anki/internal/lexicon/wiktextract"
	"anki/internal/lexicon/wiktionary"
)

// lookupTimeout bounds one live Wiktionary request. Mobile networks stall far
// more often than desktop ones, and an unbounded request would leave the UI
// spinning forever.
const lookupTimeout = 20 * time.Second

// Bridge is AnkiDroid's ContentProvider (com.ichi2.anki.api), implemented in
// Kotlin. Its method set is identical to ankidroid.Store, which it satisfies
// structurally; see that interface for the JSON shapes.
//
// The Kotlin side owns the note type (model) mapping: it resolves the "Front"
// and "Back" field names to field positions of the configured model.
type Bridge interface {
	DeckNames() (string, error)
	AddNote(deck, front, back, tags string) (int64, error)
	FindNotes(deck string) (string, error)
	UpdateField(noteID int64, field, value string) error
}

// Bridge must stay assignable to the adapter's port.
var _ ankidroid.Store = Bridge(nil)

// App is the entry point for the Android UI.
type App struct {
	svc     usecase.Service
	offline bool
	closer  io.Closer // the offline dictionary, when it holds a file open
}

// NewApp wires the use cases to AnkiDroid (via bridge) and a dictionary. dictPath
// is the offline SQLite dump (from cmd/wikt-import); when it is empty, the file
// does not exist yet (e.g. not downloaded) or cannot be opened, lookups go to
// the live Wiktionary API instead — check Offline to see which one is in use.
func NewApp(bridge Bridge, dictPath string) (*App, error) {
	if bridge == nil {
		return nil, errors.New("mobile: bridge is nil")
	}

	// stderr is redirected to logcat by the gomobile runtime.
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	dict, offline := newDictionary(log, dictPath)

	return wire(dict, bridge, offline), nil
}

func wire(dict usecase.Dictionary, store ankidroid.Store, offline bool) *App {
	app := &App{
		svc:     usecase.NewService(dict, ankidroid.NewAdapter(store)),
		offline: offline,
	}

	if c, ok := dict.(io.Closer); ok {
		app.closer = c
	}

	return app
}

// Close releases what the App holds open (the offline dictionary file). Kotlin
// must call it on every App it replaces or abandons — a rebuilt App after a
// dictionary download or a retry would otherwise leak one SQLite handle each
// time. The App must not be used afterwards; closing twice is harmless.
func (a *App) Close() error {
	if a.closer == nil {
		return nil
	}

	return a.closer.Close()
}

// newDictionary opens the offline SQLite dictionary at dictPath, or falls back
// to live Wiktionary. A file that is present but unusable (a broken download, a
// dump from another schema version) is deliberately not an error: failing here
// would leave the app unable to start, with no way to reach the screen that
// downloads a good dictionary.
func newDictionary(log *slog.Logger, dictPath string) (usecase.Dictionary, bool) {
	if dictPath != "" {
		if _, err := os.Stat(dictPath); err == nil {
			c, err := wiktextract.OpenSQLite(dictPath)
			if err == nil {
				return c, true
			}

			log.Warn("offline dictionary unusable, using live Wiktionary", "path", dictPath, "err", err)
		}
	}

	return wiktionary.NewClient(log, wiktionary.WithHTTPClient(&http.Client{Timeout: lookupTimeout})), false
}

// Offline reports whether lookups use the offline dump rather than the live
// Wiktionary API.
func (a *App) Offline() bool { return a.offline }

// Decks lists the AnkiDroid deck names.
func (a *App) Decks() (*StringList, error) {
	decks, err := a.svc.Decks(context.Background())
	if err != nil {
		return nil, err
	}

	names := make([]string, len(decks))
	for i, d := range decks {
		names[i] = string(d)
	}

	return &StringList{items: names}, nil
}

// Preview looks up a word and builds the card that would be added, without
// writing anything. It returns a nil Note (null in Kotlin) and no error when
// the word is not in the dictionary, so the UI can tell "not found" from a
// real failure — gomobile does not carry sentinel errors across.
func (a *App) Preview(lemma string) (*Note, error) {
	n, err := a.svc.PreviewWord(context.Background(), lemma)
	if errors.Is(err, lexicon.ErrNotFound) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return fromNote(n), nil
}

// Add stores a (previewed and confirmed) note in deck and returns its id.
func (a *App) Add(deck string, note *Note) (int64, error) {
	if note == nil {
		return 0, errors.New("mobile: note is nil")
	}

	id, err := a.svc.AddNote(context.Background(), flashcard.DeckName(deck), note.toNote())
	if err != nil {
		return 0, err
	}

	return int64(id), nil
}

// Scan finds the incomplete notes of deck and proposes enrichments. Fillable
// suggestions start selected, as in the TUI.
func (a *App) Scan(deck string) (*Scan, error) {
	sgs, err := a.svc.ScanDeck(context.Background(), flashcard.DeckName(deck))
	if err != nil {
		return nil, err
	}

	items := make([]*Suggestion, len(sgs))
	for i, sg := range sgs {
		items[i] = &Suggestion{
			NoteID:   int64(sg.NoteID),
			Lemma:    sg.Lemma,
			Preview:  sg.Preview,
			Skipped:  sg.Skipped,
			Reason:   sg.Reason,
			Selected: !sg.Skipped,
			fields:   sg.Fields,
		}
	}

	return &Scan{items: items}, nil
}

// Apply writes the selected, non-skipped suggestions of scan back to AnkiDroid.
func (a *App) Apply(scan *Scan) (*ApplyResult, error) {
	if scan == nil {
		return nil, errors.New("mobile: scan is nil")
	}

	var chosen []deckbuilder.Suggestion

	for _, s := range scan.items {
		if !s.Selected || s.Skipped {
			continue
		}

		if s.NoteID <= 0 {
			return nil, fmt.Errorf("mobile: suggestion for %q has invalid note id %d", s.Lemma, s.NoteID)
		}

		chosen = append(chosen, deckbuilder.Suggestion{
			NoteID:  uint64(s.NoteID),
			Lemma:   s.Lemma,
			Fields:  s.fields,
			Preview: s.Preview,
		})
	}

	updated, failed, err := a.svc.Apply(context.Background(), chosen)
	if err != nil {
		return nil, err
	}

	return &ApplyResult{Updated: updated, Failed: failed}, nil
}

// Note is a card as shown to and edited by the user. Tags is space-separated.
type Note struct {
	ID    int64
	Front string
	Back  string
	Tags  string
}

func fromNote(n flashcard.Note) *Note {
	return &Note{ID: int64(n.ID), Front: n.Front, Back: n.Back, Tags: strings.Join(n.Tags, " ")}
}

func (n *Note) toNote() flashcard.Note {
	return flashcard.Note{Front: n.Front, Back: n.Back, Tags: strings.Fields(n.Tags)}
}

// StringList is a read-only list of strings (gomobile cannot bind []string).
type StringList struct {
	items []string
}

// Len returns the number of items.
func (l *StringList) Len() int { return len(l.items) }

// Get returns item i, or "" when i is out of range.
func (l *StringList) Get(i int) string {
	if i < 0 || i >= len(l.items) {
		return ""
	}

	return l.items[i]
}

// Scan is the result of a deck scan: one Suggestion per incomplete note. The UI
// toggles Suggestion.Selected in place and passes the Scan back to App.Apply.
// It is not safe for concurrent use.
type Scan struct {
	items []*Suggestion
}

// Len returns the number of suggestions.
func (s *Scan) Len() int { return len(s.items) }

// Get returns suggestion i (shared, so edits to Selected stick), or nil when i
// is out of range.
func (s *Scan) Get(i int) *Suggestion {
	if i < 0 || i >= len(s.items) {
		return nil
	}

	return s.items[i]
}

// Suggestion is a proposed enrichment of one note. Skipped suggestions (lookup
// failed, see Reason) cannot be applied.
type Suggestion struct {
	NoteID   int64
	Lemma    string
	Preview  string
	Skipped  bool
	Reason   string
	Selected bool

	fields map[string]string // not bindable; kept for Apply
}

// ApplyResult summarizes App.Apply. Failed counts selected suggestions whose
// update AnkiDroid rejected.
type ApplyResult struct {
	Updated int
	Failed  int
}
