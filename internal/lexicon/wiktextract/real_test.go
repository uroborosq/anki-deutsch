package wiktextract

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"anki/internal/lexicon"
)

// TestRealDictionary checks the homograph and completion behavior against a
// real dictionary built by cmd/wikt-import. It is skipped unless ANKI_DICT
// names the file:
//
//	ANKI_DICT=data/de-compact.sqlite go test ./internal/lexicon/wiktextract/ -run TestRealDictionary -v
func TestRealDictionary(t *testing.T) {
	path := os.Getenv("ANKI_DICT")
	if path == "" {
		t.Skip("ANKI_DICT is not set")
	}

	c, err := Open(path)
	if err != nil {
		t.Fatalf("Open(%s): %v", path, err)
	}

	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})

	ctx := context.Background()

	has := func(words []lexicon.Word, pos lexicon.PartOfSpeech, g lexicon.Gender, lemma string) bool {
		for _, w := range words {
			if w.PartOfSpeech == pos && w.Gender == g && w.Lemma == lemma && !w.ProperName {
				return true
			}
		}

		return false
	}

	lookup := func(text string) []lexicon.Word {
		t.Helper()

		words, err := c.Lookup(ctx, text)
		if err != nil {
			t.Fatalf("Lookup(%q): %v", text, err)
		}

		t.Logf("Lookup(%q): %d entries", text, len(words))

		return words
	}

	see := lookup("See")
	if !has(see, lexicon.Noun, lexicon.Masculine, "See") || !has(see, lexicon.Noun, lexicon.Feminine, "See") {
		t.Errorf("Lookup(See) lacks a masculine and a feminine noun: %+v", see)
	}

	schmuck := lookup("schmuck")
	if !has(schmuck, lexicon.Adjective, lexicon.NoGender, "schmuck") || !has(schmuck, lexicon.Noun, lexicon.Masculine, "Schmuck") {
		t.Errorf("Lookup(schmuck) lacks the adjective schmuck and the noun Schmuck: %+v", schmuck)
	}

	essen := lookup("essen")
	var verb, noun bool

	for _, w := range essen {
		verb = verb || w.PartOfSpeech == lexicon.Verb
		noun = noun || w.PartOfSpeech == lexicon.Noun
	}

	if !verb || !noun {
		t.Errorf("Lookup(essen) lacks a verb or a noun: %+v", essen)
	}

	manche := lookup("Manche")
	if len(manche) != 1 || !manche[0].ProperName {
		t.Errorf("Lookup(Manche) = %+v, want exactly one proper name", manche)
	}

	spellings := func(text string) []string {
		t.Helper()

		ms, err := c.Complete(ctx, text, 6)
		if err != nil {
			t.Fatalf("Complete(%q): %v", text, err)
		}

		var out []string
		for _, m := range ms {
			out = append(out, m.Lemma)
		}

		t.Logf("Complete(%q): %v", text, out)

		return out
	}

	index := func(list []string, want string) int {
		for i, s := range list {
			if s == want {
				return i
			}
		}

		return -1
	}

	// The spelling list for near-misses loads in the background; give it time.
	var manchList []string

	deadline := time.Now().Add(10 * time.Second)

	for {
		if index(spellings("manche"), "manch") >= 0 || time.Now().After(deadline) {
			break
		}

		time.Sleep(100 * time.Millisecond)
	}

	if index(spellings("manche"), "manch") < 0 {
		t.Errorf("Complete(manche) does not contain manch")
	}

	manchList = spellings("manch")
	if len(manchList) == 0 || !strings.HasPrefix(strings.ToLower(manchList[0]), "manch") {
		t.Errorf("Complete(manch) = %v, want it to start with manch", manchList)
	}

	mm := index(manchList, "manchmal")
	if mm < 0 {
		t.Errorf("Complete(manch) = %v, want manchmal in it", manchList)
	}

	for i := 0; i < mm; i++ {
		words, err := c.Lookup(ctx, manchList[i])
		if err != nil {
			t.Fatalf("Lookup(%q): %v", manchList[i], err)
		}

		allNames := len(words) > 0

		for _, w := range words {
			allNames = allNames && w.ProperName
		}

		if allNames {
			t.Errorf("proper name %q precedes manchmal in Complete(manch): %v", manchList[i], manchList)
		}
	}

	spellings("gehe")
	spellings("Schmu")
	spellings("See")

	inputs := []string{"gehens", "manche", "schmuc", "essens", "bankie", "lernen", "liebes", "steuer", "gebaut", "wasser"}
	start := time.Now()

	const calls = 200
	for i := 0; i < calls; i++ {
		if _, err := c.Complete(ctx, inputs[i%len(inputs)], 6); err != nil {
			t.Fatalf("Complete: %v", err)
		}
	}

	avg := time.Since(start) / calls
	t.Logf("average Complete time over %d calls on 6-rune inputs: %v", calls, avg)

	if avg >= 50*time.Millisecond {
		t.Errorf("average Complete time %v, want under 50ms", avg)
	}
}
