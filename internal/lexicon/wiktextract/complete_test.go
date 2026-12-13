package wiktextract

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"

	"anki/internal/lexicon"
)

// words makes one plain entry per lemma.
func words(lemmas ...string) []*lexicon.Word {
	out := make([]*lexicon.Word, len(lemmas))
	for i, l := range lemmas {
		out[i] = &lexicon.Word{Lemma: l}
	}

	return out
}

// waitLoaded blocks until the background spelling list is in memory, so
// near-misses are part of the answer.
func waitLoaded(t *testing.T, c *Client) {
	t.Helper()

	select {
	case <-c.loaded:
	case <-time.After(10 * time.Second):
		t.Fatal("spelling list not loaded")
	}
}

// loadedDict builds a dictionary and waits for its spelling list.
func loadedDict(t *testing.T, ws ...*lexicon.Word) *Client {
	t.Helper()

	c := buildDict(t, ws...)
	waitLoaded(t, c)

	return c
}

// complete calls Complete and returns the suggested spellings in order.
func complete(t *testing.T, c *Client, text string) []string {
	t.Helper()

	matches, err := c.Complete(context.Background(), text, 6)
	if err != nil {
		t.Fatalf("Complete(%q): %v", text, err)
	}

	var out []string
	for _, m := range matches {
		out = append(out, m.Lemma)
	}

	return out
}

func assertSpellings(t *testing.T, c *Client, text string, want ...string) {
	t.Helper()

	if got := complete(t, c, text); !reflect.DeepEqual(got, want) {
		t.Errorf("Complete(%q) = %q, want %q", text, got, want)
	}
}

// manchDict is the neighbourhood of "manch" as the real dictionary has it:
// completions plus many 1-edit near-misses.
var manchDict = []string{"manch", "Manche", "manchmal", "mancherlei", "Mann", "Anch", "Mach", "March", "Match", "Mönch"}

func TestCompletePrefix(t *testing.T) {
	c := loadedDict(t, words(manchDict...)...)

	// Completions first; near-misses get 2 rows: same first letter first
	// (Anch is out), then shorter, then by spelling. Mann is 2 edits away and
	// a 5-rune text allows 1.
	assertSpellings(t, c, "manch", "manch", "Manche", "manchmal", "mancherlei", "Mach", "March")
}

func TestCompleteNearMiss(t *testing.T) {
	c := loadedDict(t, words(manchDict...)...)

	// One completion (manchmal neither starts with "manche" nor is within 2
	// edits of it), so the near-misses fill the rest: manch (1 edit), then
	// the 2-edit ones with the text's first letter, shortest first.
	assertSpellings(t, c, "manche", "Manche", "mancherlei", "manch", "Mach", "March", "Match")
}

// Text under 4 runes has no near-misses, so short input is not flooded with
// one-letter spellings.
func TestCompleteShortTextNoNearMisses(t *testing.T) {
	c := loadedDict(t, words("E", "G", "ge", "gehen", "geben", "Rad")...)

	assertSpellings(t, c, "ge", "ge", "geben", "gehen")
	assertSpellings(t, c, "rat")         // 3 runes: Rad is 1 edit away but not offered
	assertSpellings(t, c, "Rand", "Rad") // 4 runes: it is
}

// Near-misses take more than their 2 rows when completions run short.
func TestCompleteNearQuotaGrows(t *testing.T) {
	c := loadedDict(t, words("Haus", "Hause", "Maus", "Laus", "Haut", "Hals", "Hans", "Hau", "Aus")...)

	assertSpellings(t, c, "haus", "Haus", "Hause", "Hau", "Hals", "Hans", "Haut")
}

// Completions take the rows near-misses leave unused.
func TestCompletePrefixFillsUnusedNearRows(t *testing.T) {
	var lemmas []string
	for i := range 10 {
		lemmas = append(lemmas, "wort"+string(rune('a'+i)))
	}

	c := loadedDict(t, words(lemmas...)...)

	assertSpellings(t, c, "wort", "worta", "wortb", "wortc", "wortd", "worte", "wortf")
}

// ru makes a translated ordinary word (rank 0), name a proper name (rank 2);
// words gives untranslated ordinary ones (rank 1).
func ru(lemma string) *lexicon.Word {
	return &lexicon.Word{Lemma: lemma, Russian: []string{"перевод"}}
}

func name(lemma string) *lexicon.Word {
	return &lexicon.Word{Lemma: lemma, ProperName: true}
}

// Completions rank translated words first, then untranslated ones, then
// proper names; length only orders within a rank.
func TestCompleteRanksTranslatedFirst(t *testing.T) {
	c := loadedDict(t,
		ru("manch"), name("Manche"), &lexicon.Word{Lemma: "Manchego"}, name("Manching"), ru("manchmal"), ru("mancherlei"),
	)

	assertSpellings(t, c, "manch", "manch", "manchmal", "mancherlei", "Manchego", "Manche", "Manching")
}

// Among near-misses with the text's first letter, a translated word comes
// before a shorter proper name.
func TestCompleteNearMissRank(t *testing.T) {
	c := loadedDict(t, name("Hau"), ru("Haut"))

	assertSpellings(t, c, "haus", "Haut", "Hau")
}

// A spelling ranks as its best entry: Liebe, a translated noun and a surname,
// sorts with translated words, ahead of the shorter untranslated lieb and
// the surname-only Lieser.
func TestSpellingRankIsMinimum(t *testing.T) {
	c := loadedDict(t,
		name("Lieser"),
		&lexicon.Word{Lemma: "lieb"},
		&lexicon.Word{Lemma: "Liebe", PartOfSpeech: lexicon.Noun, Russian: []string{"любовь"}},
		name("Liebe"),
	)

	assertSpellings(t, c, "lie", "Liebe", "lieb", "Lieser")

	matches, err := c.Complete(context.Background(), "lie", 6)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}

	if ws := matches[0].Words; len(ws) != 2 || ws[0].ProperName || !ws[1].ProperName {
		t.Errorf("Liebe words = %+v, want the noun then the surname", ws)
	}
}

func TestCompleteTwoEdits(t *testing.T) {
	c := loadedDict(t, words("Schmuck")...)

	assertSpellings(t, c, "Shmukc")              // 3 edits
	assertSpellings(t, c, "Shmuck", "Schmuck")   // 1 edit
	assertSpellings(t, c, "Schmuckk", "Schmuck") // 1 edit
}

// For one folded spelling an untranslated word (rank 1) precedes a spelling
// that is only a proper name (rank 2), among exact matches and among
// near-misses; 1-edit near-misses precede 2-edit ones.
func TestCompleteOrder(t *testing.T) {
	c := loadedDict(t,
		&lexicon.Word{Lemma: "Liebe", ProperName: true},
		&lexicon.Word{Lemma: "liebe"},
		&lexicon.Word{Lemma: "lieben"},
		&lexicon.Word{Lemma: "Liebende"},
		&lexicon.Word{Lemma: "loben"},
	)

	assertSpellings(t, c, "liebe", "liebe", "Liebe", "lieben", "Liebende")
	// "lieben" has 6 runes: loben (2 edits) is allowed and closes the list,
	// while Liebende, also 2 edits away, ranks as a completion.
	assertSpellings(t, c, "lieben", "lieben", "Liebende", "liebe", "Liebe", "loben")
}

func TestCompleteGroupsHomographs(t *testing.T) {
	c := loadedDict(t,
		&lexicon.Word{Lemma: "See", PartOfSpeech: lexicon.Noun, Gender: lexicon.Masculine},
		&lexicon.Word{Lemma: "See", PartOfSpeech: lexicon.Noun, Gender: lexicon.Feminine},
	)

	matches, err := c.Complete(context.Background(), "See", 6)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}

	if len(matches) != 1 || matches[0].Lemma != "See" {
		t.Fatalf("Complete(See) = %+v, want one match See", matches)
	}

	ws := matches[0].Words
	if len(ws) != 2 || ws[0].Gender != lexicon.Masculine || ws[1].Gender != lexicon.Feminine {
		t.Errorf("Words = %+v, want masculine then feminine See", ws)
	}
}

func TestCompleteLimit(t *testing.T) {
	var lemmas []string
	for i := range 20 {
		lemmas = append(lemmas, "ab"+string(rune('a'+i))+"x")
	}

	c := loadedDict(t, words(lemmas...)...)

	if got := complete(t, c, "ab"); len(got) != 6 {
		t.Errorf("Complete(ab) = %d matches %q, want 6", len(got), got)
	}
}

func TestCompleteUmlauts(t *testing.T) {
	c := loadedDict(t, words("Äpfel", "über", "Straße")...)

	assertSpellings(t, c, "äpf", "Äpfel")
	assertSpellings(t, c, "ÄPFEL", "Äpfel")
	assertSpellings(t, c, "uber", "über")     // 1 edit, counted in runes
	assertSpellings(t, c, "Strass", "Straße") // 2 edits, 6 runes
}

// LIKE/GLOB metacharacters are ordinary characters; nothing odd errors.
func TestCompleteOddInput(t *testing.T) {
	c := loadedDict(t, words("ab", "abend", "Haus", "Obst", "a")...)

	for _, text := range []string{"", "a", "%%", "__", "a'b", "**"} {
		if _, err := c.Complete(context.Background(), text, 6); err != nil {
			t.Errorf("Complete(%q): %v", text, err)
		}
	}

	assertSpellings(t, c, "")
	assertSpellings(t, c, "a")
	assertSpellings(t, c, "%%")
	assertSpellings(t, c, "__")
}

// Until the spelling list is in memory, completions come from the index alone.
func TestCompleteBeforeLoad(t *testing.T) {
	prev := beforeLoad
	beforeLoad = func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }

	t.Cleanup(func() { beforeLoad = prev }) // runs after Close below

	c := buildDict(t, words(manchDict...)...)

	// The exact match and the completions come from the index; the
	// near-misses (Mach, March, ...) need the list.
	assertSpellings(t, c, "manch", "manch", "Manche", "manchmal", "mancherlei")
	assertSpellings(t, c, "manck")

	select {
	case <-c.loaded:
		t.Fatal("spelling list loaded despite the blocked load")
	default:
	}
}

// A full-size spelling list outgrows SQLite's page cache; the sort behind
// DISTINCT must not spill into a temp file, which the read-only VFS cannot
// create.
func TestLoadLargeDictionary(t *testing.T) {
	const n = 20000

	long := strings.Repeat("Donaudampfschifffahrtsgesellschaft", 3)

	ws := make([]*lexicon.Word, n)
	for i := range ws {
		ws[i] = &lexicon.Word{Lemma: fmt.Sprintf("%s%06d", long, i)}
	}

	c := buildDict(t, ws...)

	select {
	case <-c.done:
	case <-time.After(30 * time.Second):
		t.Fatal("spelling list load did not finish")
	}

	select {
	case <-c.loaded:
	default:
		t.Fatalf("spelling list not loaded: %v", c.loadErr)
	}

	if len(c.spellings) != n {
		t.Errorf("loaded %d spellings, want %d", len(c.spellings), n)
	}
}

// A failed spelling-list load is logged once and returned by Close;
// completions keep coming from the index.
func TestLoadFailureIsReported(t *testing.T) {
	boom := errors.New("boom")

	prev := beforeLoad
	beforeLoad = func(context.Context) error { return boom }

	t.Cleanup(func() { beforeLoad = prev })

	var logs bytes.Buffer

	prevLog := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))

	t.Cleanup(func() { slog.SetDefault(prevLog) })

	c, err := Open(writeDict(t, words(manchDict...)...))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	<-c.done // the log write happens before done closes

	assertSpellings(t, c, "manch", "manch", "Manche", "manchmal", "mancherlei")

	if err := c.Close(); !errors.Is(err, boom) {
		t.Errorf("Close = %v, want an error wrapping %v", err, boom)
	}

	if n := strings.Count(logs.String(), "spelling list not loaded"); n != 1 {
		t.Errorf("logged the load failure %d times, want once; log:\n%s", n, logs.String())
	}
}

// A load stopped by Close is no error.
func TestCloseCancelledLoad(t *testing.T) {
	prev := beforeLoad
	beforeLoad = func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }

	t.Cleanup(func() { beforeLoad = prev })

	c, err := Open(writeDict(t, words("manch")...))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	if err := c.Close(); err != nil {
		t.Errorf("Close = %v, want nil", err)
	}
}

func TestWithinDistance(t *testing.T) {
	for _, tc := range []struct {
		a, b  string
		limit int
		d     int
		ok    bool
	}{
		{"manch", "manch", 1, 0, true},
		{"manch", "manche", 1, 1, true},
		{"manch", "mann", 1, 0, false},
		{"manch", "mann", 2, 2, true},
		{"über", "uber", 1, 1, true},
		{"strass", "straße", 2, 2, true},
		{"shmukc", "schmuck", 2, 0, false},
		{"", "ab", 2, 2, true},
		{"ab", "", 1, 0, false},
		{"kitten", "sitting", 3, 3, true},
		{"kitten", "sitting", 2, 0, false},
	} {
		d, ok := withinDistance([]rune(tc.a), []rune(tc.b), tc.limit)
		if ok != tc.ok || (ok && d != tc.d) {
			t.Errorf("withinDistance(%q, %q, %d) = %d, %v, want %d, %v", tc.a, tc.b, tc.limit, d, ok, tc.d, tc.ok)
		}
	}
}

// The banded, early-exit table must agree with the full Levenshtein table.
func TestWithinDistanceMatchesFullTable(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	alphabet := []rune("abäß")

	random := func() []rune {
		r := make([]rune, rng.IntN(8))
		for i := range r {
			r[i] = alphabet[rng.IntN(len(alphabet))]
		}

		return r
	}

	for range 20000 {
		a, b, limit := random(), random(), 1+rng.IntN(3)
		want := levenshtein(a, b)

		d, ok := withinDistance(a, b, limit)
		if ok != (want <= limit) || (ok && d != want) {
			t.Fatalf("withinDistance(%q, %q, %d) = %d, %v; distance is %d", string(a), string(b), limit, d, ok, want)
		}
	}
}

func levenshtein(a, b []rune) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}

	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i

		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}

			cur[j] = min(prev[j-1]+cost, prev[j]+1, cur[j-1]+1)
		}

		prev = cur
	}

	return prev[len(b)]
}
