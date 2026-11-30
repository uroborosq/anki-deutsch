package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"anki/internal/lexicon"
	"anki/internal/lexicon/wiktextract"
)

const rawFixture = "../../internal/lexicon/wiktextract/testdata/haus.jsonl"

func lookup(t *testing.T, dict, lemma string) *lexicon.Word {
	t.Helper()

	c, err := wiktextract.Open(dict)
	if err != nil {
		t.Fatalf("Open %s: %v", dict, err)
	}
	defer func() { _ = c.Close() }()

	w, err := c.Lookup(context.Background(), lemma)
	if err != nil {
		t.Fatalf("Lookup %q: %v", lemma, err)
	}

	return w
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
