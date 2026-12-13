package anki_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"anki/internal/flashcard"
	"anki/internal/flashcard/anki"
)

// request is one AnkiConnect call as the fake Anki saw it.
type request struct {
	Action string         `json:"action"`
	Params map[string]any `json:"params"`
}

// fakeAnki answers each action with the body its handler returns and records
// every call in order.
type fakeAnki struct {
	t        *testing.T
	handlers map[string]func() string
	calls    []request
}

func (f *fakeAnki) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)

	var req request
	if err := json.Unmarshal(body, &req); err != nil {
		f.t.Errorf("decode request: %v", err)
	}

	f.calls = append(f.calls, req)

	handler, ok := f.handlers[req.Action]
	if !ok {
		f.t.Errorf("unexpected action %q", req.Action)

		handler = func() string { return `{"result":null,"error":"unexpected"}` }
	}

	_, _ = io.WriteString(w, handler())
}

func (f *fakeAnki) actions() []string {
	out := make([]string, len(f.calls))
	for i, c := range f.calls {
		out[i] = c.Action
	}

	return out
}

func (f *fakeAnki) count(action string) int {
	n := 0

	for _, c := range f.calls {
		if c.Action == action {
			n++
		}
	}

	return n
}

func reply(body string) func() string { return func() string { return body } }

// newFakeAnki starts a fake Anki; addNote always succeeds with id 7.
func newFakeAnki(t *testing.T, handlers map[string]func() string) (*fakeAnki, *anki.Adapter) {
	t.Helper()

	if _, ok := handlers["addNote"]; !ok {
		handlers["addNote"] = reply(`{"result":7,"error":null}`)
	}

	fake := &fakeAnki{t: t, handlers: handlers}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	return fake, anki.NewAdapter(newClient(srv.URL))
}

var hund = flashcard.Note{Front: "der Hund", Back: "собака\nPlural: die Hunde", Translation: "собака", Tags: []string{"german"}}

func TestAddCreatesNoteTypeOnce(t *testing.T) {
	fake, a := newFakeAnki(t, map[string]func() string{
		"modelNames":  reply(`{"result":["Basic","Cloze"],"error":null}`),
		"createModel": reply(`{"result":{"id":1},"error":null}`),
	})

	for range 2 {
		if _, err := a.Add(context.Background(), "DEUTSCH", hund); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	want := []string{"modelNames", "createModel", "addNote", "addNote"}
	if got := fake.actions(); !reflect.DeepEqual(got, want) {
		t.Fatalf("actions = %v, want %v", got, want)
	}

	nt := flashcard.DefaultNoteType()
	p := fake.calls[1].Params

	if p["modelName"] != "anki-deutsch" || p["css"] != nt.CSS || p["isCloze"] != false {
		t.Errorf("createModel params = %v", p)
	}

	if want := []any{"Front", "Back", "Translation"}; !reflect.DeepEqual(p["inOrderFields"], want) {
		t.Errorf("inOrderFields = %v, want %v", p["inOrderFields"], want)
	}

	wantTemplates := []any{
		map[string]any{"Name": nt.Templates[0].Name, "Front": nt.Templates[0].Question, "Back": nt.Templates[0].Answer},
		map[string]any{"Name": nt.Templates[1].Name, "Front": nt.Templates[1].Question, "Back": nt.Templates[1].Answer},
	}
	if !reflect.DeepEqual(p["cardTemplates"], wantTemplates) {
		t.Errorf("cardTemplates = %v, want %v", p["cardTemplates"], wantTemplates)
	}
}

func TestAddUsesExistingNoteType(t *testing.T) {
	fake, a := newFakeAnki(t, map[string]func() string{
		"modelNames": reply(`{"result":["Basic","anki-deutsch"],"error":null}`),
		// The user may have added fields of their own; that is fine.
		"modelFieldNames": reply(`{"result":["Front","Back","Translation","Extra"],"error":null}`),
	})

	for range 2 {
		if _, err := a.Add(context.Background(), "DEUTSCH", hund); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	want := []string{"modelNames", "modelFieldNames", "addNote", "addNote"}
	if got := fake.actions(); !reflect.DeepEqual(got, want) {
		t.Fatalf("actions = %v, want %v", got, want)
	}

	if got := fake.calls[1].Params["modelName"]; got != "anki-deutsch" {
		t.Errorf("modelFieldNames asked about %v", got)
	}
}

func TestAddRejectsNoteTypeWithoutField(t *testing.T) {
	fake, a := newFakeAnki(t, map[string]func() string{
		"modelNames":      reply(`{"result":["anki-deutsch"],"error":null}`),
		"modelFieldNames": reply(`{"result":["Front","Back"],"error":null}`),
	})

	_, err := a.Add(context.Background(), "DEUTSCH", hund)
	if err == nil || !strings.Contains(err.Error(), `note type "anki-deutsch" lacks field "Translation"`) {
		t.Fatalf("err = %v, want the lacks-field error", err)
	}

	// The user's note type is left alone and no half-filled note is created.
	if fake.count("addNote") != 0 || fake.count("createModel") != 0 {
		t.Errorf("actions = %v, want no addNote and no createModel", fake.actions())
	}
}

func TestAddRetriesNoteTypeCheckAfterFailure(t *testing.T) {
	down := true
	_, a := newFakeAnki(t, map[string]func() string{
		"modelNames": func() string {
			if down {
				return `{"result":null,"error":"collection is not available"}`
			}

			return `{"result":["anki-deutsch"],"error":null}`
		},
		"modelFieldNames": reply(`{"result":["Front","Back","Translation"],"error":null}`),
	})

	if _, err := a.Add(context.Background(), "DEUTSCH", hund); err == nil {
		t.Fatal("Add succeeded while Anki could not list its note types")
	}

	down = false

	if id, err := a.Add(context.Background(), "DEUTSCH", hund); err != nil || id != 7 {
		t.Fatalf("second Add = %d, %v; want 7, nil", id, err)
	}
}

func TestAddSendsThreeFields(t *testing.T) {
	fake, a := newFakeAnki(t, map[string]func() string{
		"modelNames":      reply(`{"result":["anki-deutsch"],"error":null}`),
		"modelFieldNames": reply(`{"result":["Front","Back","Translation"],"error":null}`),
	})

	// A word without a Russian translation is still added: the field goes out
	// empty and Anki creates only the forward card.
	bare := flashcard.Note{Front: "das Haus", Back: "Plural: die Häuser", Tags: []string{"german", "auto"}}

	for _, n := range []flashcard.Note{hund, bare} {
		if id, err := a.Add(context.Background(), "DEUTSCH", n); err != nil || id != 7 {
			t.Fatalf("Add(%q) = %d, %v", n.Front, id, err)
		}
	}

	first := fake.calls[2].Params["note"].(map[string]any)
	if first["deckName"] != "DEUTSCH" || first["modelName"] != "anki-deutsch" {
		t.Errorf("note = %v", first)
	}

	if want := []any{"german"}; !reflect.DeepEqual(first["tags"], want) {
		t.Errorf("tags = %v, want %v", first["tags"], want)
	}

	want := map[string]any{"Front": "der Hund", "Back": "собака\nPlural: die Hunde", "Translation": "собака"}
	if !reflect.DeepEqual(first["fields"], want) {
		t.Errorf("fields = %v, want %v", first["fields"], want)
	}

	second := fake.calls[3].Params["note"].(map[string]any)

	want = map[string]any{"Front": "das Haus", "Back": "Plural: die Häuser", "Translation": ""}
	if !reflect.DeepEqual(second["fields"], want) {
		t.Errorf("fields = %v, want %v", second["fields"], want)
	}
}
