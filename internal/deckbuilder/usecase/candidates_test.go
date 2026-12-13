package usecase

import (
	"reflect"
	"testing"

	"anki/internal/lexicon"
)

func noun(lemma string, g lexicon.Gender) lexicon.Word {
	return lexicon.Word{Lemma: lemma, PartOfSpeech: lexicon.Noun, Gender: g}
}

func name(lemma string) lexicon.Word {
	return lexicon.Word{Lemma: lemma, PartOfSpeech: lexicon.Noun, ProperName: true}
}

func TestParseFront(t *testing.T) {
	tests := []struct {
		front string
		lemma string
		want  hints
	}{
		{"der See", "See", hints{genders: []lexicon.Gender{lexicon.Masculine}}},
		{"eine Bank", "Bank", hints{genders: []lexicon.Gender{lexicon.Feminine}}},
		{"ein Haus", "Haus", hints{genders: []lexicon.Gender{lexicon.Masculine, lexicon.Neuter}}},
		{"sich freuen", "freuen", hints{reflexive: true}},
		{"entspannen sich", "entspannen", hints{reflexive: true}},
		{"Bauer n", "Bauer", hints{}},
		{"essen", "essen", hints{}},
	}
	for _, tt := range tests {
		lemma, h := parseFront(tt.front)
		if lemma != tt.lemma || !reflect.DeepEqual(h, tt.want) {
			t.Errorf("parseFront(%q) = %q, %+v; want %q, %+v", tt.front, lemma, h, tt.lemma, tt.want)
		}
	}
}

func TestNarrowArticle(t *testing.T) {
	words := []lexicon.Word{noun("See", lexicon.Masculine), noun("See", lexicon.Feminine)}

	got := narrow(words, "See", hints{genders: []lexicon.Gender{lexicon.Masculine}}, false)
	if len(got) != 1 || got[0].Gender != lexicon.Masculine {
		t.Errorf("masculine: got %+v", got)
	}

	got = narrow(words, "See", hints{genders: []lexicon.Gender{lexicon.Neuter}}, false)
	if len(got) != 2 {
		t.Errorf("neuter: got %d words, want 2", len(got))
	}
}

func TestNarrowSich(t *testing.T) {
	words := []lexicon.Word{
		{Lemma: "freuen", PartOfSpeech: lexicon.Verb},
		{Lemma: "Freuen", PartOfSpeech: lexicon.Noun},
	}

	got := narrow(words, "freuen", hints{reflexive: true}, false)
	if len(got) != 1 || got[0].PartOfSpeech != lexicon.Verb {
		t.Errorf("got %+v", got)
	}
}

func TestNarrowScanDropsNamesAndCase(t *testing.T) {
	words := []lexicon.Word{
		noun("Schmuck", lexicon.Masculine),
		name("Schmuck"),
		{Lemma: "schmuck", PartOfSpeech: lexicon.Adjective},
	}

	got := narrow(words, "Schmuck", hints{}, true)
	if len(got) != 1 || got[0].PartOfSpeech != lexicon.Noun || got[0].ProperName {
		t.Errorf("scan: got %+v", got)
	}

	if got := narrow(words, "Schmuck", hints{}, false); len(got) != 3 {
		t.Errorf("no scan: got %d words, want 3", len(got))
	}
}

func TestRank(t *testing.T) {
	words := []lexicon.Word{
		{Lemma: "schmuck", PartOfSpeech: lexicon.Adjective},
		name("Schmuck"),
		noun("Schmuck", lexicon.Masculine),
	}

	got := rank(words, "schmuck")
	if got[0].PartOfSpeech != lexicon.Adjective || got[1].ProperName || !got[2].ProperName {
		t.Errorf("got %+v", got)
	}
}

func TestVariantsSeparateFronts(t *testing.T) {
	got := variants([]lexicon.Word{noun("See", lexicon.Masculine), noun("See", lexicon.Feminine)})
	if len(got) != 2 || got[0].Note.Front != "der See" || got[1].Note.Front != "die See" {
		t.Fatalf("got %+v", got)
	}

	if !got[0].Preselected || !got[1].Preselected {
		t.Error("both variants should be preselected")
	}
}

func TestVariantsMergeSameFront(t *testing.T) {
	a := noun("Bank", lexicon.Feminine)
	a.Plural, a.Russian = "Bänke", []string{"скамья"}
	b := noun("Bank", lexicon.Feminine)
	b.Plural, b.Russian = "Banken", []string{"банк"}

	got := variants([]lexicon.Word{a, b})
	if len(got) != 1 || got[0].Note.Front != "die Bank" {
		t.Fatalf("got %+v", got)
	}

	want := "1. скамья\nPlural: die Bänke\n\n2. банк\nPlural: die Banken"
	if got[0].Note.Back != want {
		t.Errorf("Back = %q, want %q", got[0].Note.Back, want)
	}
}

func TestVariantsCollapseIdentical(t *testing.T) {
	a := noun("Bank", lexicon.Feminine)
	a.Russian = []string{"банк"}

	got := variants([]lexicon.Word{a, a})
	if len(got) != 1 || got[0].Note.Back != "банк" {
		t.Errorf("got %+v", got)
	}
}

func TestVariantsPreselectNames(t *testing.T) {
	got := variants([]lexicon.Word{noun("Liebe", lexicon.Feminine), name("Liebe")})
	if len(got) != 2 {
		t.Fatalf("got %d variants, want 2", len(got))
	}

	if !got[0].Preselected || got[0].ProperName {
		t.Errorf("noun variant: %+v", got[0])
	}

	if got[1].Preselected || !got[1].ProperName {
		t.Errorf("name variant: %+v", got[1])
	}

	got = variants([]lexicon.Word{name("Manche")})
	if len(got) != 1 || !got[0].Preselected || !got[0].ProperName {
		t.Errorf("lone name: %+v", got)
	}
}

func TestGloss(t *testing.T) {
	words := []lexicon.Word{
		{Russian: []string{"озеро", "водоём"}},
		{Russian: []string{"озеро", "водоём"}},
		{Definitions: []string{"an manchen Orten", "zweite"}},
		{},
	}

	if got, want := gloss(words), "озеро, водоём; an manchen Orten"; got != want {
		t.Errorf("gloss = %q, want %q", got, want)
	}
}

func TestTranslateTranslation(t *testing.T) {
	w := noun("Obst", lexicon.Neuter)
	w.Plural, w.Russian = "—", []string{"фрукты", "плоды"}

	if got := translate(&w).Translation; got != "фрукты, плоды" {
		t.Errorf("Translation = %q", got)
	}

	// Without a Russian translation there is no reverse question, even though
	// Back still has the forms.
	bare := noun("Haus", lexicon.Neuter)
	bare.Plural = "Häuser"

	if got := translate(&bare).Translation; got != "" {
		t.Errorf("Translation = %q, want empty", got)
	}
}

func TestVariantsMergedTranslation(t *testing.T) {
	a := noun("Bank", lexicon.Feminine)
	a.Plural, a.Russian = "Bänke", []string{"скамья"}
	b := noun("Bank", lexicon.Feminine)
	b.Plural, b.Russian = "Banken", []string{"банк"}
	// Same translation as a, different forms: merged into Back, not repeated.
	c := noun("Bank", lexicon.Feminine)
	c.Plural, c.Russian = "Bankes", []string{"скамья"}
	// No translation at all: contributes nothing.
	d := noun("Bank", lexicon.Feminine)
	d.Plural = "Bänken"

	got := variants([]lexicon.Word{a, b, c, d})
	if len(got) != 1 {
		t.Fatalf("got %d variants, want 1", len(got))
	}

	if want := "скамья; банк"; got[0].Note.Translation != want {
		t.Errorf("Translation = %q, want %q", got[0].Note.Translation, want)
	}
}

func TestVariantsSingleTranslation(t *testing.T) {
	a := noun("See", lexicon.Masculine)
	a.Russian = []string{"озеро"}

	got := variants([]lexicon.Word{a})
	if len(got) != 1 || got[0].Note.Translation != "озеро" {
		t.Fatalf("got %+v", got)
	}
}
