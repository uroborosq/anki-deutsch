package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"anki/internal/lexicon"
	"anki/internal/lexicon/wiktextract"
)

const rawFixture = "../../internal/lexicon/wiktextract/testdata/haus.jsonl"

// lookup returns the first entry for lemma in an import output. The client
// reads only SQLite, so a JSONL output is first converted with -compact, as
// task dict does.
func lookup(t *testing.T, dict, lemma string) *lexicon.Word {
	t.Helper()

	if !strings.HasSuffix(dict, ".sqlite") && !strings.HasSuffix(dict, ".db") {
		converted := dict + ".sqlite"
		if err := run(dict, converted, true); err != nil {
			t.Fatalf("convert %s: %v", dict, err)
		}

		dict = converted
	}

	c, err := wiktextract.Open(dict)
	if err != nil {
		t.Fatalf("Open %s: %v", dict, err)
	}
	defer func() { _ = c.Close() }()

	words, err := c.Lookup(context.Background(), lemma)
	if err != nil {
		t.Fatalf("Lookup %q: %v", lemma, err)
	}

	return &words[0]
}

func TestRunWritesSQLiteBySuffix(t *testing.T) {
	out := filepath.Join(t.TempDir(), "de.sqlite")

	if err := run(rawFixture, out, false); err != nil {
		t.Fatalf("run: %v", err)
	}

	header := make([]byte, 15)

	f, err := os.Open(out)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}

	_, _ = f.Read(header)
	_ = f.Close()

	if string(header) != "SQLite format 3" {
		t.Fatalf("output is not an SQLite file: %q", header)
	}

	if w := lookup(t, out, "Haus"); w.Plural != "Häuser" {
		t.Errorf("Plural = %q, want Häuser", w.Plural)
	}
}

func TestRunStillWritesJSONL(t *testing.T) {
	out := filepath.Join(t.TempDir(), "de.jsonl")

	if err := run(rawFixture, out, false); err != nil {
		t.Fatalf("run: %v", err)
	}

	if w := lookup(t, out, "Haus"); w.Plural != "Häuser" {
		t.Errorf("Plural = %q, want Häuser", w.Plural)
	}
}

func TestRunCompactInput(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "compact.jsonl")
	out := filepath.Join(dir, "de.db")

	line, err := json.Marshal(lexicon.Word{Lemma: "Obst", Gender: lexicon.Neuter})
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(in, append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := run(in, out, true); err != nil {
		t.Fatalf("run: %v", err)
	}

	if w := lookup(t, out, "Obst"); w.Gender != lexicon.Neuter {
		t.Errorf("Gender = %v, want Neuter", w.Gender)
	}
}

// Every lemma entry is kept (der See and die See are two words); inflected
// "form-of" pages are still dropped.
func TestImportKeepsHomographs(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "raw.jsonl")
	raw := `{"word": "See", "pos": "noun", "lang_code": "de", "tags": ["masculine"], "senses": [{"glosses": ["Binnengewässer"]}]}
{"word": "See", "pos": "noun", "lang_code": "de", "tags": ["feminine"], "senses": [{"glosses": ["Meer"]}]}
{"word": "Sees", "pos": "noun", "lang_code": "de", "tags": ["form-of"], "senses": [{"glosses": ["Genitiv Singular des Substantivs See"]}]}
`

	if err := os.WriteFile(in, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "de.sqlite")
	if err := run(in, out, false); err != nil {
		t.Fatalf("run: %v", err)
	}

	c, err := wiktextract.Open(out)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = c.Close() }()

	if c.Len() != 2 {
		t.Errorf("Len = %d, want 2", c.Len())
	}

	words, err := c.Lookup(context.Background(), "See")
	if err != nil {
		t.Fatalf("Lookup See: %v", err)
	}

	if len(words) != 2 || words[0].Gender != lexicon.Masculine || words[1].Gender != lexicon.Feminine {
		t.Errorf("Lookup See = %+v, want der See then die See", words)
	}
}

// kaikki has served dumps with bytes left over after the gzip stream; like
// gzip(1), the import reads the stream and ignores what follows it.
func TestRunIgnoresGarbageAfterGzipStream(t *testing.T) {
	raw, err := os.ReadFile(rawFixture)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	var buf bytes.Buffer

	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write(raw)
	_ = gz.Close()

	buf.WriteString("not a gzip member")

	in := filepath.Join(t.TempDir(), "dump.jsonl.gz")
	if err := os.WriteFile(in, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write input: %v", err)
	}

	out := filepath.Join(t.TempDir(), "de.jsonl")

	if err := run(in, out, false); err != nil {
		t.Fatalf("run: %v", err)
	}

	if w := lookup(t, out, "Haus"); w.Plural != "Häuser" {
		t.Errorf("Plural = %q, want Häuser", w.Plural)
	}
}
