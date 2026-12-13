package usecase_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"anki/internal/deckbuilder"
	"anki/internal/deckbuilder/usecase"
	"anki/internal/deckbuilder/usecase/usecasetest"
	"anki/internal/flashcard"
	"anki/internal/lexicon"
)

func TestTranslate(t *testing.T) {
	tests := []struct {
		name      string
		word      *lexicon.Word
		wantFront string
		wantBack  string
	}{
		{
			name: "noun",
			word: &lexicon.Word{
				Lemma:        "Haus",
				PartOfSpeech: lexicon.Noun,
				Gender:       lexicon.Neuter,
				Plural:       "Häuser",
				Definitions:  []string{"house", "building"},
			},
			wantFront: "das Haus",
			wantBack:  "Plural: die Häuser\n──\nhouse\nbuilding",
		},
		{
			name: "noun with russian translation",
			word: &lexicon.Word{
				Lemma:        "Obst",
				PartOfSpeech: lexicon.Noun,
				Gender:       lexicon.Neuter,
				Russian:      []string{"фрукты", "плоды"},
				Definitions:  []string{"essbare Früchte"},
			},
			wantFront: "das Obst",
			wantBack:  "фрукты, плоды\n──\nessbare Früchte",
		},
		{
			name: "noun drops no-plural placeholder",
			word: &lexicon.Word{
				Lemma:        "Obst",
				PartOfSpeech: lexicon.Noun,
				Gender:       lexicon.Neuter,
				Plural:       "—",
				Russian:      []string{"фрукты"},
			},
			wantFront: "das Obst",
			wantBack:  "фрукты",
		},
		{
			name: "noun without article or plural",
			word: &lexicon.Word{
				Lemma:        "Milch",
				PartOfSpeech: lexicon.Noun,
				Definitions:  []string{"milk"},
			},
			wantFront: "Milch",
			wantBack:  "milk",
		},
		{
			name: "verb reflexive",
			word: &lexicon.Word{
				Lemma:        "freuen",
				PartOfSpeech: lexicon.Verb,
				PartizipII:   "gefreut",
				Auxiliary:    "haben",
				Praeteritum:  "freute",
				Reflexive:    true,
				Definitions:  []string{"to be glad"},
			},
			wantFront: "sich freuen",
			wantBack:  "Partizip II: gefreut · Hilfsverb: haben\nPräteritum: freute\n──\nto be glad",
		},
		{
			name: "verb non-reflexive",
			word: &lexicon.Word{
				Lemma:        "gehen",
				PartOfSpeech: lexicon.Verb,
				PartizipII:   "gegangen",
				Auxiliary:    "sein",
				Definitions:  []string{"to go"},
			},
			wantFront: "gehen",
			wantBack:  "Partizip II: gegangen · Hilfsverb: sein\n──\nto go",
		},
		{
			name: "adjective",
			word: &lexicon.Word{
				Lemma:        "schnell",
				PartOfSpeech: lexicon.Adjective,
				Comparative:  "schneller",
				Superlative:  "am schnellsten",
				Definitions:  []string{"fast"},
			},
			wantFront: "schnell",
			wantBack:  "Komparativ: schneller\nSuperlativ: am schnellsten\n──\nfast",
		},
		{
			name: "unknown",
			word: &lexicon.Word{
				Lemma:       "hallo",
				Definitions: []string{"hello", "hi"},
			},
			wantFront: "hallo",
			wantBack:  "hello\nhi",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			note := usecaseTranslate(t, tt.word)
			if note.Front != tt.wantFront {
				t.Errorf("Front = %q, want %q", note.Front, tt.wantFront)
			}

			if note.Back != tt.wantBack {
				t.Errorf("Back = %q, want %q", note.Back, tt.wantBack)
			}

			wantTags := []string{"german", "auto"}
			if !reflect.DeepEqual(note.Tags, wantTags) {
				t.Errorf("Tags = %v, want %v", note.Tags, wantTags)
			}
		})
	}
}

// usecaseTranslate exercises translate through the public PreviewWord path, since
// translate itself is unexported. It returns the Note of the first variant.
func usecaseTranslate(t *testing.T, w *lexicon.Word) flashcard.Note {
	t.Helper()

	dict := usecasetest.FakeDictionary{
		LookupFunc: func(ctx context.Context, lemma string) ([]lexicon.Word, error) {
			return []lexicon.Word{*w}, nil
		},
	}

	svc := usecase.NewService(dict, usecasetest.FakeCards{})

	variants, err := svc.PreviewWord(context.Background(), w.Lemma)
	if err != nil {
		t.Fatalf("PreviewWord returned error: %v", err)
	}

	return variants[0].Note
}

func TestExtractLemma(t *testing.T) {
	tests := []struct {
		front string
		want  string
	}{
		{"das Haus", "Haus"},
		{"der Tisch", "Tisch"},
		{"die Katze", "Katze"},
		{"ein Mann", "Mann"},
		{"eine Frau", "Frau"},
		{"sich freuen", "freuen"},
		{"gehen", "gehen"},
		{"  das Haus  ", "Haus"},

		// Real DEUTSCH-deck noise: plural/grammar markers, symbols, HTML,
		// hyphenated inflections and comma-separated alternatives.
		{"Der Bauer n", "Bauer"},
		{"der bildschirm e", "bildschirm"},
		{"die jahrezahle en", "jahrezahle"},
		{"das Gewerbe =", "Gewerbe"},
		{"das kloster = ö", "kloster"},
		{"Der kaugummi-s", "kaugummi"},
		{"arbeitnehmer in", "arbeitnehmer"},
		{"der job<br>", "job"},
		{"verletzung&nbsp;", "verletzung"},
		{"die ursache n, der grunde", "ursache"},
		{"die alleinerziehende =", "alleinerziehende"},
		{"die Station -en", "Station"},
		{"das Kaufhaus -er", "Kaufhaus"},
		{"die Abfahrt (ab)", "Abfahrt"},
		{"das Feuerzeug (-e)", "Feuerzeug"},
		{"der Aschenbecher (-)", "Aschenbecher"},
		// Reflexive "sich" is dropped whether it leads or trails.
		{"sich verwöhne", "verwöhne"},
		{"entspannen sich", "entspannen"},
		{"sich umziehen", "umziehen"},
		// Phrases keep their words; only trailing markers are dropped.
		{"zur verfügung stehen", "zur verfügung stehen"},
	}
	for _, tt := range tests {
		// extractLemma is unexported; exercise it via ScanDeck's lookup arg.
		got := scanLemma(t, tt.front)
		if got != tt.want {
			t.Errorf("extractLemma(%q) = %q, want %q", tt.front, got, tt.want)
		}
	}
}

// scanLemma recovers the lemma extractLemma produced by observing the value
// ScanDeck passes to Dictionary.Lookup.
func scanLemma(t *testing.T, front string) string {
	t.Helper()

	var seen string

	dict := usecasetest.FakeDictionary{
		LookupFunc: func(ctx context.Context, lemma string) ([]lexicon.Word, error) {
			seen = lemma
			return nil, lexicon.ErrNotFound
		},
	}
	cards := usecasetest.FakeCards{
		FindIncompleteFunc: func(ctx context.Context, deck flashcard.DeckName) ([]flashcard.Note, error) {
			return []flashcard.Note{{ID: 1, Front: front}}, nil
		},
	}

	svc := usecase.NewService(dict, cards)
	if _, err := svc.ScanDeck(context.Background(), "deck"); err != nil {
		t.Fatalf("ScanDeck returned error: %v", err)
	}

	return seen
}

func TestPreviewThenAddHappyPath(t *testing.T) {
	word := &lexicon.Word{
		Lemma:        "Haus",
		PartOfSpeech: lexicon.Noun,
		Gender:       lexicon.Neuter,
		Plural:       "Häuser",
		Definitions:  []string{"house"},
	}

	var (
		gotDeck flashcard.DeckName
		gotNote flashcard.Note
	)

	dict := usecasetest.FakeDictionary{
		LookupFunc: func(ctx context.Context, lemma string) ([]lexicon.Word, error) {
			return []lexicon.Word{*word}, nil
		},
	}
	cards := usecasetest.FakeCards{
		AddFunc: func(ctx context.Context, deck flashcard.DeckName, note flashcard.Note) (uint64, error) {
			gotDeck = deck
			gotNote = note

			return 42, nil
		},
	}
	svc := usecase.NewService(dict, cards)

	variants, err := svc.PreviewWord(context.Background(), "Haus")
	if err != nil {
		t.Fatalf("PreviewWord error: %v", err)
	}

	id, err := svc.AddNote(context.Background(), "vocab", variants[0].Note)
	if err != nil {
		t.Fatalf("AddNote error: %v", err)
	}

	if id != 42 {
		t.Errorf("id = %d, want 42", id)
	}

	if gotDeck != "vocab" {
		t.Errorf("deck = %q, want vocab", gotDeck)
	}

	want := flashcard.Note{
		Front: "das Haus",
		Back:  "Plural: die Häuser\n──\nhouse",
		Tags:  []string{"german", "auto"},
	}
	if !reflect.DeepEqual(gotNote, want) {
		t.Errorf("note = %+v, want %+v", gotNote, want)
	}
}

func TestPreviewWordLookupError(t *testing.T) {
	wantErr := errors.New("boom")
	dict := usecasetest.FakeDictionary{
		LookupFunc: func(ctx context.Context, lemma string) ([]lexicon.Word, error) {
			return nil, wantErr
		},
	}
	cards := usecasetest.FakeCards{
		AddFunc: func(ctx context.Context, deck flashcard.DeckName, note flashcard.Note) (uint64, error) {
			t.Fatal("Add should not be called on lookup error")
			return 0, nil
		},
	}

	svc := usecase.NewService(dict, cards)
	if _, err := svc.PreviewWord(context.Background(), "x"); !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want %v", err, wantErr)
	}
}

func TestScanDeckFound(t *testing.T) {
	word := &lexicon.Word{
		Lemma:        "Haus",
		PartOfSpeech: lexicon.Noun,
		Gender:       lexicon.Neuter,
		Plural:       "Häuser",
		Definitions:  []string{"house"},
	}
	dict := usecasetest.FakeDictionary{
		LookupFunc: func(ctx context.Context, lemma string) ([]lexicon.Word, error) {
			return []lexicon.Word{*word}, nil
		},
	}
	cards := usecasetest.FakeCards{
		FindIncompleteFunc: func(ctx context.Context, deck flashcard.DeckName) ([]flashcard.Note, error) {
			return []flashcard.Note{{ID: 7, Front: "das Haus"}}, nil
		},
	}
	svc := usecase.NewService(dict, cards)

	got, err := svc.ScanDeck(context.Background(), "deck")
	if err != nil {
		t.Fatalf("ScanDeck error: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("got %d suggestions, want 1", len(got))
	}

	wantBack := "Plural: die Häuser\n──\nhouse"

	want := deckbuilder.Suggestion{
		NoteID:  7,
		Lemma:   "Haus",
		Front:   "das Haus",
		Fields:  map[string]string{"Back": wantBack},
		Preview: wantBack,
		Choices: []deckbuilder.Choice{{
			Front:   "das Haus",
			Fields:  map[string]string{"Back": wantBack},
			Preview: wantBack,
		}},
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("suggestion = %+v, want %+v", got[0], want)
	}
}

func TestScanDeckNotFound(t *testing.T) {
	dict := usecasetest.FakeDictionary{
		LookupFunc: func(ctx context.Context, lemma string) ([]lexicon.Word, error) {
			return nil, lexicon.ErrNotFound
		},
	}
	cards := usecasetest.FakeCards{
		FindIncompleteFunc: func(ctx context.Context, deck flashcard.DeckName) ([]flashcard.Note, error) {
			return []flashcard.Note{{ID: 9, Front: "der Quux"}}, nil
		},
	}
	svc := usecase.NewService(dict, cards)

	got, err := svc.ScanDeck(context.Background(), "deck")
	if err != nil {
		t.Fatalf("ScanDeck error: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("got %d suggestions, want 1", len(got))
	}

	want := deckbuilder.Suggestion{
		NoteID:  9,
		Lemma:   "Quux",
		Skipped: true,
		Reason:  "not found",
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("suggestion = %+v, want %+v", got[0], want)
	}
}

func TestApply(t *testing.T) {
	var updates []uint64

	cards := usecasetest.FakeCards{
		UpdateFunc: func(ctx context.Context, id uint64, fields map[string]string) error {
			updates = append(updates, id)
			return nil
		},
	}
	dict := usecasetest.FakeDictionary{}
	svc := usecase.NewService(dict, cards)

	suggestions := []deckbuilder.Suggestion{
		{NoteID: 1, Fields: map[string]string{"Back": "a"}},
		{NoteID: 2, Skipped: true, Reason: "not found"},
		{NoteID: 3, Fields: map[string]string{"Back": "c"}},
	}

	updated, skipped, err := svc.Apply(context.Background(), suggestions)
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}

	if updated != 2 {
		t.Errorf("updated = %d, want 2", updated)
	}

	if skipped != 1 {
		t.Errorf("skipped = %d, want 1", skipped)
	}

	if !reflect.DeepEqual(updates, []uint64{1, 3}) {
		t.Errorf("updated ids = %v, want [1 3]", updates)
	}
}

func TestApplyUpdateErrorCountsSkipped(t *testing.T) {
	cards := usecasetest.FakeCards{
		UpdateFunc: func(ctx context.Context, id uint64, fields map[string]string) error {
			if id == 2 {
				return errors.New("update failed")
			}

			return nil
		},
	}
	svc := usecase.NewService(usecasetest.FakeDictionary{}, cards)
	suggestions := []deckbuilder.Suggestion{
		{NoteID: 1, Fields: map[string]string{"Back": "a"}},
		{NoteID: 2, Fields: map[string]string{"Back": "b"}},
	}

	updated, skipped, err := svc.Apply(context.Background(), suggestions)
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}

	if updated != 1 || skipped != 1 {
		t.Errorf("updated=%d skipped=%d, want 1 and 1", updated, skipped)
	}
}

func wordsDict(words ...lexicon.Word) usecasetest.FakeDictionary {
	return usecasetest.FakeDictionary{
		LookupFunc: func(ctx context.Context, lemma string) ([]lexicon.Word, error) {
			return words, nil
		},
	}
}

func seeWords() []lexicon.Word {
	return []lexicon.Word{
		{Lemma: "See", PartOfSpeech: lexicon.Noun, Gender: lexicon.Masculine, Russian: []string{"озеро"}},
		{Lemma: "See", PartOfSpeech: lexicon.Noun, Gender: lexicon.Feminine, Russian: []string{"море"}},
	}
}

func scanFronts(t *testing.T, dict usecase.Dictionary, fronts ...string) ([]deckbuilder.Suggestion, usecase.Service, map[uint64]string) {
	t.Helper()

	updates := map[uint64]string{}

	cards := usecasetest.FakeCards{
		FindIncompleteFunc: func(ctx context.Context, deck flashcard.DeckName) ([]flashcard.Note, error) {
			var notes []flashcard.Note
			for i, f := range fronts {
				notes = append(notes, flashcard.Note{ID: uint64(i + 1), Front: f})
			}

			return notes, nil
		},
		UpdateFunc: func(ctx context.Context, id uint64, fields map[string]string) error {
			updates[id] = fields["Back"]
			return nil
		},
	}

	svc := usecase.NewService(dict, cards)

	sgs, err := svc.ScanDeck(context.Background(), "deck")
	if err != nil {
		t.Fatalf("ScanDeck: %v", err)
	}

	return sgs, svc, updates
}

func TestPreviewWordTypedArticle(t *testing.T) {
	svc := usecase.NewService(wordsDict(seeWords()...), usecasetest.FakeCards{})

	got, err := svc.PreviewWord(context.Background(), "der See")
	if err != nil || len(got) != 1 || got[0].Note.Front != "der See" {
		t.Errorf("der See: %+v, %v", got, err)
	}

	got, err = svc.PreviewWord(context.Background(), "See")
	if err != nil || len(got) != 2 {
		t.Errorf("See: %+v, %v", got, err)
	}
}

func TestPreviewWordCaseDoesNotNarrow(t *testing.T) {
	dict := wordsDict(
		lexicon.Word{Lemma: "Schmuck", PartOfSpeech: lexicon.Noun, Gender: lexicon.Masculine},
		lexicon.Word{Lemma: "schmuck", PartOfSpeech: lexicon.Adjective},
	)
	svc := usecase.NewService(dict, usecasetest.FakeCards{})

	got, err := svc.PreviewWord(context.Background(), "schmuck")
	if err != nil || len(got) != 2 || got[0].Note.Front != "schmuck" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestScanAmbiguous(t *testing.T) {
	sgs, _, _ := scanFronts(t, wordsDict(seeWords()...), "See", "die See")

	if len(sgs[0].Choices) != 2 || !sgs[0].Ambiguous() || sgs[0].Front != "der See" {
		t.Fatalf("See: %+v", sgs[0])
	}

	if sgs[0].Fields["Back"] != sgs[0].Choices[0].Fields["Back"] {
		t.Error("Fields should mirror the first choice")
	}

	if len(sgs[1].Choices) != 1 || sgs[1].Front != "die See" {
		t.Errorf("die See: %+v", sgs[1])
	}
}

func TestScanChoicesHaveOwnFields(t *testing.T) {
	sgs, _, _ := scanFronts(t, wordsDict(seeWords()...), "See")

	sgs[0].Choices[0].Fields["Back"] = "changed"

	if sgs[0].Choices[1].Fields["Back"] == "changed" {
		t.Error("choices share a Fields map")
	}
}

func TestScanNotFound(t *testing.T) {
	dict := usecasetest.FakeDictionary{
		LookupFunc: func(ctx context.Context, lemma string) ([]lexicon.Word, error) {
			return nil, lexicon.ErrNotFound
		},
	}

	sgs, _, _ := scanFronts(t, dict, "Xyz")
	if !sgs[0].Skipped || sgs[0].Reason != "not found" || len(sgs[0].Choices) != 0 {
		t.Errorf("got %+v", sgs[0])
	}
}

func TestApplyUsesChosen(t *testing.T) {
	sgs, svc, updates := scanFronts(t, wordsDict(seeWords()...), "See")

	sg := sgs[0].Choose(1)
	if _, _, err := svc.Apply(context.Background(), []deckbuilder.Suggestion{sg}); err != nil {
		t.Fatal(err)
	}

	if updates[1] != sgs[0].Choices[1].Fields["Back"] || updates[1] == sgs[0].Choices[0].Fields["Back"] {
		t.Errorf("updated with %q", updates[1])
	}
}

func completer(calls *[]string, matches []lexicon.Match) usecasetest.FakeCompleter {
	return usecasetest.FakeCompleter{
		FakeDictionary: wordsDict(),
		CompleteFunc: func(ctx context.Context, text string, limit int) ([]lexicon.Match, error) {
			*calls = append(*calls, fmt.Sprintf("%s/%d", text, limit))
			return matches, nil
		},
	}
}

func TestCompleteGloss(t *testing.T) {
	var calls []string

	c := completer(&calls, []lexicon.Match{
		{Lemma: "See", Words: []lexicon.Word{{Russian: []string{"озеро"}}, {Russian: []string{"море"}}}},
		{Lemma: "manchenorts", Words: []lexicon.Word{{Definitions: []string{"an manchen Orten"}}}},
	})

	got, err := usecase.NewService(c, usecasetest.FakeCards{}).Complete(context.Background(), "Se")
	if err != nil {
		t.Fatal(err)
	}

	want := []deckbuilder.Completion{
		{Lemma: "See", Gloss: "озеро; море", Text: "See"},
		{Lemma: "manchenorts", Gloss: "an manchen Orten", Text: "manchenorts"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestCompleteShortText(t *testing.T) {
	var calls []string

	svc := usecase.NewService(completer(&calls, nil), usecasetest.FakeCards{})

	for _, text := range []string{"", "a", "der "} {
		if got, err := svc.Complete(context.Background(), text); got != nil || err != nil {
			t.Errorf("Complete(%q) = %v, %v", text, got, err)
		}
	}

	if len(calls) != 0 {
		t.Errorf("completer called: %v", calls)
	}
}

func TestCompleteWithoutCompleter(t *testing.T) {
	got, err := usecase.NewService(wordsDict(), usecasetest.FakeCards{}).Complete(context.Background(), "See")
	if got != nil || err != nil {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestCompleteStripsArticle(t *testing.T) {
	var calls []string

	svc := usecase.NewService(completer(&calls, nil), usecasetest.FakeCards{})
	if _, err := svc.Complete(context.Background(), "der Se"); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(calls, []string{"Se/6"}) {
		t.Errorf("calls = %v", calls)
	}
}

func TestCompleteTextKeepsArticle(t *testing.T) {
	cases := []struct{ text, lemma, want string }{
		{"der Se", "See", "der See"},
		{"sich freu", "freuen", "sich freuen"},
		{"Se", "See", "See"},
	}

	for _, c := range cases {
		var calls []string

		svc := usecase.NewService(completer(&calls, []lexicon.Match{{Lemma: c.lemma}}), usecasetest.FakeCards{})

		got, err := svc.Complete(context.Background(), c.text)
		if err != nil || len(got) != 1 {
			t.Fatalf("Complete(%q) = %+v, %v", c.text, got, err)
		}

		if got[0].Text != c.want || got[0].Lemma != c.lemma {
			t.Errorf("Complete(%q) = %+v, want Text %q", c.text, got[0], c.want)
		}
	}
}

func emptyDict() usecasetest.FakeDictionary {
	return usecasetest.FakeDictionary{
		LookupFunc: func(ctx context.Context, lemma string) ([]lexicon.Word, error) {
			return nil, nil
		},
	}
}

func TestPreviewWordEmptyLookupIsNotFound(t *testing.T) {
	svc := usecase.NewService(emptyDict(), usecasetest.FakeCards{})

	if _, err := svc.PreviewWord(context.Background(), "Xyz"); !errors.Is(err, lexicon.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestScanDeckEmptyLookupIsNotFound(t *testing.T) {
	sgs, _, _ := scanFronts(t, emptyDict(), "Xyz")
	if !sgs[0].Skipped || sgs[0].Reason != "not found" || len(sgs[0].Choices) != 0 {
		t.Errorf("got %+v", sgs[0])
	}
}

func TestScanDeckTranslationField(t *testing.T) {
	dict := usecasetest.FakeDictionary{
		LookupFunc: func(ctx context.Context, lemma string) ([]lexicon.Word, error) {
			w := lexicon.Word{Lemma: lemma, PartOfSpeech: lexicon.Noun, Gender: lexicon.Neuter}
			if lemma == "Obst" {
				w.Russian = []string{"фрукты"}
			}

			return []lexicon.Word{w}, nil
		},
	}
	cards := usecasetest.FakeCards{
		FindIncompleteFunc: func(ctx context.Context, deck flashcard.DeckName) ([]flashcard.Note, error) {
			return []flashcard.Note{
				{ID: 1, Front: "das Obst"},
				{ID: 2, Front: "das Obst", Translation: "моё"},
				{ID: 3, Front: "das Obst", Translation: " \n"},
				{ID: 4, Front: "das Haus"},
			}, nil
		},
	}
	svc := usecase.NewService(dict, cards)

	got, err := svc.ScanDeck(context.Background(), "deck")
	if err != nil {
		t.Fatalf("ScanDeck error: %v", err)
	}

	want := []map[string]string{
		{"Back": "фрукты", "Translation": "фрукты"},
		{"Back": "фрукты"}, // the note's own Translation is kept
		{"Back": "фрукты", "Translation": "фрукты"},
		{"Back": ""}, // no Russian translation: nothing to write, nothing wiped
	}

	if len(got) != len(want) {
		t.Fatalf("got %d suggestions, want %d", len(got), len(want))
	}

	for i := range want {
		if !reflect.DeepEqual(got[i].Fields, want[i]) {
			t.Errorf("note %d: Fields = %v, want %v", got[i].NoteID, got[i].Fields, want[i])
		}

		if !reflect.DeepEqual(got[i].Choices[0].Fields, want[i]) {
			t.Errorf("note %d: choice Fields = %v, want %v", got[i].NoteID, got[i].Choices[0].Fields, want[i])
		}
	}
}
