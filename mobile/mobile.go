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
// The note type is defined in Go (flashcard.DefaultNoteType) and handed to
// AddNote as JSON. The Kotlin side finds or creates it in AnkiDroid and maps
// the field names to the field positions of that note type.
type Bridge interface {
	DeckNames() (string, error)
	AddNote(deck, noteType, front, back, translation, tags string) (int64, error)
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

// Preview looks up a word and builds the cards that would be added, one Variant
// per distinct reading (der See / die See), without writing anything. It
// returns nil Variants (null in Kotlin) and no error when the word is not in
// the dictionary, so the UI can tell "not found" from a real failure — gomobile
// does not carry sentinel errors across.
func (a *App) Preview(lemma string) (*Variants, error) {
	vs, err := a.svc.PreviewWord(context.Background(), lemma)
	if errors.Is(err, lexicon.ErrNotFound) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	items := make([]*Variant, len(vs))
	for i, v := range vs {
		items[i] = &Variant{Note: fromNote(v.Note), Preselected: v.Preselected, ProperName: v.ProperName}
	}

	return &Variants{items: items}, nil
}

// Complete suggests spellings for a partly typed word. It never returns nil on
// success; the list is empty when there is nothing to suggest (text too short,
// or a dictionary without completion such as live Wiktionary).
func (a *App) Complete(text string) (*Completions, error) {
	cs, err := a.svc.Complete(context.Background(), text)
	if err != nil {
		return nil, err
	}

	items := make([]*Completion, len(cs))
	for i, c := range cs {
		items[i] = &Completion{Lemma: c.Lemma, Gloss: c.Gloss, Text: c.Text}
	}

	return &Completions{items: items}, nil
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

// Scan finds the incomplete notes of deck and proposes enrichments. A suggestion starts
// selected only when it is fillable and unambiguous; one with several candidate
// fillings waits for the user to pick (Suggestion.Choose) and select it.
func (a *App) Scan(deck string) (*Scan, error) {
	sgs, err := a.svc.ScanDeck(context.Background(), flashcard.DeckName(deck))
	if err != nil {
		return nil, err
	}

	items := make([]*Suggestion, len(sgs))
	for i, sg := range sgs {
		items[i] = newSuggestion(sg)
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

		sg := s.sg
		sg.NoteID = uint64(s.NoteID)
		chosen = append(chosen, sg)
	}

	updated, failed, err := a.svc.Apply(context.Background(), chosen)
	if err != nil {
		return nil, err
	}

	return &ApplyResult{Updated: updated, Failed: failed}, nil
}

// Note is a card as shown to and edited by the user. Translation is the
// question of the reverse (Russian to German) card; empty means the note gets
// no reverse card. Tags is space-separated.
type Note struct {
	ID          int64
	Front       string
	Back        string
	Translation string
	Tags        string
}

func fromNote(n flashcard.Note) *Note {
	return &Note{
		ID: int64(n.ID), Front: n.Front, Back: n.Back, Translation: n.Translation,
		Tags: strings.Join(n.Tags, " "),
	}
}

func (n *Note) toNote() flashcard.Note {
	return flashcard.Note{Front: n.Front, Back: n.Back, Translation: n.Translation, Tags: strings.Fields(n.Tags)}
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
// failed, see Reason) cannot be applied. A note with several candidate fillings
// (homographs) has ChoiceCount > 1: Choose switches the active one, which Front
// and Preview mirror and Apply writes.
type Suggestion struct {
	NoteID   int64
	Lemma    string
	Front    string
	Preview  string
	Skipped  bool
	Reason   string
	Selected bool // starts true only when !Skipped and there is exactly one choice

	sg deckbuilder.Suggestion // not bindable; the active choice is kept for Apply
}

func newSuggestion(sg deckbuilder.Suggestion) *Suggestion {
	return &Suggestion{
		NoteID:   int64(sg.NoteID),
		Lemma:    sg.Lemma,
		Front:    sg.Front,
		Preview:  sg.Preview,
		Skipped:  sg.Skipped,
		Reason:   sg.Reason,
		Selected: !sg.Skipped && len(sg.Choices) == 1,
		sg:       sg,
	}
}

// ChoiceCount is the number of candidate fillings; 0 when the suggestion is
// skipped.
func (s *Suggestion) ChoiceCount() int { return len(s.sg.Choices) }

// Chosen is the index of the active choice.
func (s *Suggestion) Chosen() int { return s.sg.Chosen }

// Choose makes choice i active (wrapping around) and updates Front and Preview.
func (s *Suggestion) Choose(i int) {
	s.sg = s.sg.Choose(i)
	s.Front = s.sg.Front
	s.Preview = s.sg.Preview
}

// Variants is the read-only list of cards a looked-up word can produce.
type Variants struct {
	items []*Variant
}

// Len returns the number of variants.
func (v *Variants) Len() int { return len(v.items) }

// Get returns variant i, or nil when i is out of range.
func (v *Variants) Get(i int) *Variant {
	if i < 0 || i >= len(v.items) {
		return nil
	}

	return v.items[i]
}

// Variant is one candidate card. Preselected variants are the ones the UI should
// tick by default; ProperName marks a name rather than a common word.
type Variant struct {
	Note        *Note
	Preselected bool
	ProperName  bool
}

// Completions is the read-only list of typing suggestions.
type Completions struct {
	items []*Completion
}

// Len returns the number of completions.
func (c *Completions) Len() int { return len(c.items) }

// Get returns completion i, or nil when i is out of range.
func (c *Completions) Get(i int) *Completion {
	if i < 0 || i >= len(c.items) {
		return nil
	}

	return c.items[i]
}

// Completion is one suggested spelling with a short gloss. Lemma and Gloss are
// displayed; Text is what the word field becomes when the row is picked (the
// typed article or "sich", then the lemma).
type Completion struct{ Lemma, Gloss, Text string }

// ApplyResult summarizes App.Apply. Failed counts selected suggestions whose
// update AnkiDroid rejected.
type ApplyResult struct {
	Updated int
	Failed  int
}
