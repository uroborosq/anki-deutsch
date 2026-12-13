// Command wikt-import trims a raw kaikki.org German Wiktionary (dewiktionary)
// JSONL dump into the compact dictionary the offline lexicon Client reads: one
// lexicon.Word per German lemma entry (homographs such as der See and die See
// are separate entries; inflected "form-of" pages are dropped), with the heavy
// inflection tables, examples and sounds left out. Run it once after
// downloading the dump.
//
// Usage:
//
//	wikt-import -in kaikki.org-dictionary-Deutsch.jsonl -out de-compact.jsonl
//	wikt-import -in kaikki.org-dictionary-Deutsch.jsonl -out de-compact.sqlite
//	wikt-import -compact -in de-compact.jsonl -out de-compact.sqlite
//
// The input may be plain .jsonl or .jsonl.gz / .jsonl.bz2 (detected by suffix).
// Bytes after the end of a gzip stream are ignored with a warning, as gzip(1)
// does.
// The output format follows the -out suffix: .sqlite or .db gives the SQLite
// dictionary the client reads, anything else an intermediate JSONL dump. With
// -compact the input is such a JSONL dump rather than a raw kaikki one, to
// convert it to SQLite.
package main

import (
	"bufio"
	"compress/bzip2"
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"anki/internal/lexicon"
	"anki/internal/lexicon/wiktextract"
)

func main() {
	in := flag.String("in", "", "raw kaikki Deutsch JSONL dump (.jsonl, .gz or .bz2)")
	out := flag.String("out", "", "compact output path; .sqlite or .db writes SQLite, anything else JSONL")
	compact := flag.Bool("compact", false, "the input is a compact JSONL dump, not a raw kaikki dump")

	flag.Parse()

	if *in == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}

	if err := run(*in, *out, *compact); err != nil {
		fmt.Fprintln(os.Stderr, "wikt-import:", err)
		os.Exit(1)
	}
}

func run(inPath, outPath string, compact bool) (err error) {
	f, err := os.Open(inPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	var r io.Reader = bufio.NewReaderSize(f, 1<<20)

	switch {
	case strings.HasSuffix(inPath, ".gz"):
		gz, err := gzip.NewReader(r)
		if err != nil {
			return err
		}
		defer func() { _ = gz.Close() }()

		r = gzipStream{gz}
	case strings.HasSuffix(inPath, ".bz2"):
		r = bzip2.NewReader(r)
	}

	out, err := newSink(outPath)
	if err != nil {
		return err
	}

	// A failed import must not leave a half-written dictionary behind.
	defer func() {
		if cerr := out.Close(); err == nil {
			err = cerr
		}

		if err != nil {
			_ = os.Remove(outPath)
		}
	}()

	parse := wiktextract.ParseEntry
	if compact {
		parse = parseCompact
	}

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<24) // some verb entries are hundreds of KB

	var read, kept int
	for sc.Scan() {
		read++

		w, ok := parse(sc.Bytes())
		if !ok {
			continue
		}

		if err := out.Add(w); err != nil {
			return err
		}

		kept++
		if read%200000 == 0 {
			fmt.Fprintf(os.Stderr, "\r%d read, %d entries kept", read, kept)
		}
	}

	if err := sc.Err(); err != nil {
		return fmt.Errorf("read %s: %w", inPath, err)
	}

	fmt.Fprintf(os.Stderr, "\rdone: %d read, %d entries written to %s\n", read, kept, outPath)

	return nil
}

// gzipStream reads a gzip file the way gzip(1) does: bytes after the last
// member that are not another member are ignored with a warning instead of
// failing the import. kaikki has served dumps with such a tail.
type gzipStream struct{ gz *gzip.Reader }

func (s gzipStream) Read(p []byte) (int, error) {
	n, err := s.gz.Read(p)
	// NewReader has already accepted the first header, so a bad one here
	// belongs to whatever follows a complete member.
	if errors.Is(err, gzip.ErrHeader) {
		fmt.Fprintln(os.Stderr, "\nwikt-import: ignoring trailing bytes after the gzip stream")

		return n, io.EOF
	}

	return n, err
}

// parseCompact reads one line of a compact JSONL dump.
func parseCompact(line []byte) (*lexicon.Word, bool) {
	var w lexicon.Word
	if err := json.Unmarshal(line, &w); err != nil || w.Lemma == "" {
		return nil, false
	}

	return &w, true
}

// sink is where the kept words go: a JSONL file or an SQLite dictionary.
type sink interface {
	Add(w *lexicon.Word) error
	Close() error
}

func newSink(path string) (sink, error) {
	if strings.HasSuffix(path, ".sqlite") || strings.HasSuffix(path, ".db") {
		return wiktextract.CreateSQLite(path)
	}

	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}

	bw := bufio.NewWriterSize(f, 1<<20)

	return &jsonlSink{f: f, bw: bw, enc: json.NewEncoder(bw)}, nil
}

type jsonlSink struct {
	f   *os.File
	bw  *bufio.Writer
	enc *json.Encoder
}

func (s *jsonlSink) Add(w *lexicon.Word) error { return s.enc.Encode(w) }

func (s *jsonlSink) Close() error {
	err := s.bw.Flush()
	if cerr := s.f.Close(); err == nil {
		err = cerr
	}

	return err
}
