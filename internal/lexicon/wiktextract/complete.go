package wiktextract

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"anki/internal/lexicon"
)

const (
	// minCompleteRunes: shorter text gets no suggestions.
	minCompleteRunes = 2
	// minNearRunes: from this many runes, near-misses 1 edit away are
	// suggested.
	minNearRunes = 4
	// minTwoEditRunes: from this many runes, near-misses 2 edits away too.
	minTwoEditRunes = 6
	// nearQuota: rows near-misses may take while there are completions to
	// fill the rest.
	nearQuota = 2
)

// Suggestion groups, in the order they are listed.
const (
	groupExact  = iota // the folded spelling is the folded text
	groupPrefix        // starts with the text
	groupNear1         // 1 edit away
	groupNear2         // 2 edits away
)

// beforeLoad, when set, runs at the start of the spelling-list load. Tests use
// it to hold the load back (it must return once ctx is done) or to fail it
// with the error it returns.
var beforeLoad func(ctx context.Context) error

// spelling is one distinct lemma spelling kept in memory for the near-miss
// scan.
type spelling struct {
	lemma, folded string
	n             int32 // runes in folded
	rank          int32 // best entry rank (see entryRank)
}

// load reads the distinct spellings into memory for Complete's near-miss
// scan. It runs once, in the background, from Open; Close cancels it. If it
// fails, loaded stays open, Complete keeps answering from the index only, the
// failure is logged and Close returns it. A load stopped by Close is no error.
func (c *Client) load(ctx context.Context) {
	defer close(c.done)

	if err := c.readSpellings(ctx); err != nil && ctx.Err() == nil {
		c.loadErr = err
		slog.Default().Warn("wiktextract: spelling list not loaded; suggestions fall back to prefix completions", "err", err)
	}
}

// readSpellings loads the spelling list and publishes it by closing loaded.
func (c *Client) readSpellings(ctx context.Context) error {
	if beforeLoad != nil {
		if err := beforeLoad(ctx); err != nil {
			return err
		}
	}

	rows, err := c.db.db.QueryContext(ctx, spellingsQuery)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	list := make([]spelling, 0, c.db.count)

	for rows.Next() {
		var s spelling
		if err := rows.Scan(&s.lemma, &s.folded, &s.rank); err != nil {
			return err
		}

		if s.folded == s.lemma {
			s.folded = s.lemma // share the bytes: most spellings are lowercase
		}

		s.n = int32(utf8.RuneCountInString(s.folded))
		list = append(list, s)
	}

	if err := rows.Err(); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	c.spellings = slices.Clip(list) // allocated for every entry, not spelling
	close(c.loaded)

	return nil
}

// query is the folded text being completed.
type query struct {
	folded   string
	runes    []rune
	maxEdits int // 0: no near-misses
}

// near places a spelling (folded, and as runes) in its near-miss group; ok is
// false when it is no near-miss: too far, or an exact match or completion,
// which belong to earlier groups.
func (q query) near(folded string, runes []rune) (group int, ok bool) {
	if strings.HasPrefix(folded, q.folded) { // also folded == q.folded
		return 0, false
	}

	d, ok := withinDistance(q.runes, runes, q.maxEdits)

	switch {
	case !ok:
		return 0, false
	case d == 1:
		return groupNear1, true
	default:
		return groupNear2, true
	}
}

// candidate is a spelling that may be suggested.
type candidate struct {
	lemma, folded string
	group         int
	far           bool // near-miss whose first rune differs from the text's
	rank          int  // best entry rank (see entryRank)
	n             int  // runes in folded
	words         []lexicon.Word
}

// Complete suggests spellings for a partly typed word, ignoring case, with
// every entry of each spelling. Text under 2 runes gives nothing. Otherwise
// the rows are, in this order:
//
//   - the spellings equal to the text;
//   - completions (spellings starting with the text): by rank, then shortest
//     first;
//   - near-misses: 1 edit away, then 2 edits away, each with the spellings
//     sharing the text's first letter first, then by rank, then shortest
//     first. Text of 4 runes or more gets 1-edit near-misses, of 6 or more
//     also 2-edit ones.
//
// A spelling's rank is its best entry's: a translated word, then an
// untranslated one, then a proper name (see entryRank). Ties go by folded
// spelling. Near-misses get up to 2 of the rows left after the exact matches,
// completions the rest; whichever kind falls short leaves its rows to the
// other.
//
// Until the background load of the spelling list finishes there are no
// near-misses. Safe for concurrent use.
func (c *Client) Complete(ctx context.Context, text string, limit int) ([]lexicon.Match, error) {
	runes := []rune(strings.ToLower(text))
	if len(runes) < minCompleteRunes || limit <= 0 {
		return nil, nil
	}

	q := query{folded: string(runes), runes: runes}

	switch {
	case len(runes) >= minTwoEditRunes:
		q.maxEdits = 2
	case len(runes) >= minNearRunes:
		q.maxEdits = 1
	}

	exact, prefix, err := c.prefixCandidates(ctx, q, limit)
	if err != nil {
		return nil, err
	}

	var near []*candidate

	select {
	case <-c.loaded:
		near = c.nearCandidates(q)
	default:
	}

	takeExact := min(len(exact), limit)
	left := limit - takeExact
	quota := min(nearQuota, len(near), left)
	takePrefix := min(len(prefix), left-quota)
	takeNear := min(len(near), left-takePrefix)

	matches := make([]lexicon.Match, 0, limit)

	for _, part := range []struct {
		cands []*candidate
		take  int
	}{{exact, takeExact}, {prefix, takePrefix}, {near, takeNear}} {
		picked, err := c.pick(ctx, part.cands, part.take)
		if err != nil {
			return nil, err
		}

		for _, cand := range picked {
			matches = append(matches, lexicon.Match{Lemma: cand.lemma, Words: cand.words})
		}
	}

	return matches, nil
}

// pick returns the first take candidates in suggestion order, with their
// entries.
func (c *Client) pick(ctx context.Context, cands []*candidate, take int) ([]*candidate, error) {
	if take <= 0 {
		return nil, nil
	}

	slices.SortFunc(cands, compareCandidates)

	picked := make([]*candidate, 0, take)

	for _, cand := range cands {
		if len(picked) == take {
			break
		}

		words, err := c.db.spelling(ctx, cand.lemma, cand.folded)
		if err != nil {
			return nil, err
		}

		if len(words) == 0 {
			continue // cannot happen with a read-only dictionary
		}

		cand.words = words
		picked = append(picked, cand)
	}

	return picked, nil
}

// compareCandidates orders suggestions of one kind: by group, same first
// letter as the text first (near-misses), rank, rune length, folded
// spelling, and finally by exact spelling so the order is total. For
// completions it matches prefixQuery's ORDER BY.
func compareCandidates(a, b *candidate) int {
	return cmp.Or(
		cmp.Compare(a.group, b.group),
		compareBool(a.far, b.far),
		cmp.Compare(a.rank, b.rank),
		cmp.Compare(a.n, b.n),
		strings.Compare(a.folded, b.folded),
		strings.Compare(a.lemma, b.lemma),
	)
}

// compareBool orders false before true.
func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	default:
		return -1
	}
}

// prefixCandidates reads from the index the spellings equal to the text and
// the completions, in suggestion order, until it has limit completions.
func (c *Client) prefixCandidates(ctx context.Context, q query, limit int) (exact, prefix []*candidate, err error) {
	upper, ok := prefixEnd(q.folded)
	if !ok {
		// Only U+10FFFF runes: nothing sorts above the prefix by incrementing,
		// so cap it with one more; that misses only spellings continuing
		// with the noncharacter U+10FFFF.
		upper = q.folded + string(unicode.MaxRune)
	}

	rows, err := c.db.prefix.QueryContext(ctx, q.folded, upper)
	if err != nil {
		return nil, nil, queryErr(ctx, "complete", q.folded, err)
	}
	defer func() { _ = rows.Close() }()

	for len(prefix) < limit && rows.Next() {
		var lemma, folded string

		var rank int
		if err := rows.Scan(&lemma, &folded, &rank); err != nil {
			return nil, nil, queryErr(ctx, "complete", q.folded, err)
		}

		cand := &candidate{lemma: lemma, folded: folded, rank: rank, n: utf8.RuneCountInString(folded)}

		if folded == q.folded {
			cand.group = groupExact
			exact = append(exact, cand)

			continue
		}

		cand.group = groupPrefix
		prefix = append(prefix, cand)
	}

	if err := rows.Err(); err != nil {
		return nil, nil, queryErr(ctx, "complete", q.folded, err)
	}

	return exact, prefix, nil
}

// nearCandidates returns the in-memory spellings that are near-misses for q.
func (c *Client) nearCandidates(q query) []*candidate {
	if q.maxEdits == 0 {
		return nil
	}

	var (
		near []*candidate
		buf  []rune
	)

	for i := range c.spellings {
		s := &c.spellings[i]

		if n := int(s.n); n < len(q.runes)-q.maxEdits || n > len(q.runes)+q.maxEdits {
			continue
		}

		buf = appendRunes(buf[:0], s.folded)

		if group, ok := q.near(s.folded, buf); ok {
			near = append(near, &candidate{
				lemma: s.lemma, folded: s.folded, group: group, rank: int(s.rank), n: int(s.n),
				far: buf[0] != q.runes[0],
			})
		}
	}

	return near
}

// prefixEnd returns the least string above every string that starts with s:
// s with its last rune incremented (a maximal last rune is dropped and the one
// before it incremented). ok is false when every rune is maximal.
func prefixEnd(s string) (string, bool) {
	r := []rune(s)

	for i := len(r) - 1; i >= 0; i-- {
		next := r[i] + 1
		if next >= 0xD800 && next <= 0xDFFF { // surrogates are no runes
			next = 0xE000
		}

		if next <= unicode.MaxRune {
			r[i] = next
			return string(r[:i+1]), true
		}
	}

	return "", false
}

func appendRunes(dst []rune, s string) []rune {
	for _, r := range s {
		dst = append(dst, r)
	}

	return dst
}

// withinDistance returns the Levenshtein distance between a and b when it is
// at most limit. It only fills the band of the table within limit of the
// diagonal and gives up as soon as a row exceeds limit.
func withinDistance(a, b []rune, limit int) (int, bool) {
	if len(a)-len(b) > limit || len(b)-len(a) > limit {
		return 0, false
	}

	inf := limit + 1 // any distance above limit

	var rowA, rowB [64]int

	prev, cur := rowA[:], rowB[:]
	if len(b)+1 > len(prev) {
		prev, cur = make([]int, len(b)+1), make([]int, len(b)+1)
	}

	prev, cur = prev[:len(b)+1], cur[:len(b)+1]

	for j := range prev {
		prev[j] = min(j, inf)
	}

	for i := 1; i <= len(a); i++ {
		lo, hi := i-limit, min(len(b), i+limit)
		if lo < 1 {
			lo = 1
		}

		best := inf

		if lo == 1 {
			cur[0] = min(i, inf)
			best = cur[0]
		} else {
			cur[lo-1] = inf
		}

		for j := lo; j <= hi; j++ {
			v := prev[j-1]
			if a[i-1] != b[j-1] {
				v++
			}

			v = min(v, prev[j]+1, cur[j-1]+1, inf)
			cur[j] = v
			best = min(best, v)
		}

		if hi < len(b) {
			cur[hi+1] = inf
		}

		if best > limit {
			return 0, false
		}

		prev, cur = cur, prev
	}

	d := prev[len(b)]

	return d, d <= limit
}
