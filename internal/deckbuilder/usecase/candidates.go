package usecase

import (
	"slices"
	"strconv"
	"strings"

	"anki/internal/deckbuilder"
	"anki/internal/lexicon"
)

// narrow keeps the words the hints allow. Each filter applies only if it
// leaves at least one word. scan additionally drops proper names when an
// ordinary word exists and prefers the exact-case spelling.
func narrow(words []lexicon.Word, lemma string, h hints, scan bool) []lexicon.Word {
	keep := func(cur []lexicon.Word, pred func(*lexicon.Word) bool) []lexicon.Word {
		var out []lexicon.Word

		for i := range cur {
			if pred(&cur[i]) {
				out = append(out, cur[i])
			}
		}

		if len(out) == 0 {
			return cur
		}

		return out
	}

	out := slices.Clone(words)

	if scan {
		out = keep(out, func(w *lexicon.Word) bool { return !w.ProperName })
	}

	if len(h.genders) > 0 {
		out = keep(out, func(w *lexicon.Word) bool {
			return w.PartOfSpeech == lexicon.Noun && slices.Contains(h.genders, w.Gender)
		})
	}

	if h.reflexive {
		out = keep(out, func(w *lexicon.Word) bool { return w.PartOfSpeech == lexicon.Verb })
	}

	if scan {
		out = keep(out, func(w *lexicon.Word) bool { return w.Lemma == lemma })
	}

	return out
}

// rank orders words stably: ordinary before proper names, exact-case spelling
// before other case, then dump order.
func rank(words []lexicon.Word, lemma string) []lexicon.Word {
	out := slices.Clone(words)
	slices.SortStableFunc(out, func(a, b lexicon.Word) int {
		if a.ProperName != b.ProperName {
			if a.ProperName {
				return 1
			}

			return -1
		}

		ea, eb := a.Lemma == lemma, b.Lemma == lemma
		if ea != eb {
			if ea {
				return -1
			}

			return 1
		}

		return 0
	})

	return out
}

// variants turns ranked words into cards: one per distinct front, merging
// words that share a front into one numbered Back, and their distinct
// translations into one Translation.
func variants(words []lexicon.Word) []deckbuilder.Variant {
	type group struct {
		backs    []string
		russian  []string // distinct non-empty translations, first seen first
		note     int      // index of the first word's note
		ordinary bool     // at least one merged word is not a proper name
	}

	var (
		groups []*group
		index  = map[string]*group{}
		notes  = make([]deckbuilder.Variant, 0, len(words))
	)

	for i := range words {
		n := translate(&words[i])
		notes = append(notes, deckbuilder.Variant{Note: n})

		g, ok := index[n.Front]
		if !ok {
			g = &group{note: i}
			index[n.Front] = g
			groups = append(groups, g)
		}

		if !slices.Contains(g.backs, n.Back) {
			g.backs = append(g.backs, n.Back)
		}

		if n.Translation != "" && !slices.Contains(g.russian, n.Translation) {
			g.russian = append(g.russian, n.Translation)
		}

		if !words[i].ProperName {
			g.ordinary = true
		}
	}

	anyOrdinary := false

	for _, g := range groups {
		anyOrdinary = anyOrdinary || g.ordinary
	}

	out := make([]deckbuilder.Variant, 0, len(groups))

	for _, g := range groups {
		note := notes[g.note].Note
		if len(g.backs) > 1 {
			blocks := make([]string, len(g.backs))
			for i, b := range g.backs {
				blocks[i] = strconv.Itoa(i+1) + ". " + b
			}

			note.Back = strings.Join(blocks, "\n\n")
		}

		note.Translation = strings.Join(g.russian, "; ")

		out = append(out, deckbuilder.Variant{
			Note:        note,
			Preselected: g.ordinary || !anyOrdinary,
			ProperName:  !g.ordinary,
		})
	}

	return out
}

// gloss is the short description of a typing suggestion: Russian translations
// per word (or the first German definition), words joined by "; ".
func gloss(words []lexicon.Word) string {
	var parts []string

	for i := range words {
		w := &words[i]

		part := strings.Join(w.Russian, ", ")
		if part == "" && len(w.Definitions) > 0 {
			part = w.Definitions[0]
		}

		if part != "" && !slices.Contains(parts, part) {
			parts = append(parts, part)
		}
	}

	return strings.Join(parts, "; ")
}
