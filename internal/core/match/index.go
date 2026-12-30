package match

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nightah/encore/internal/core/media"
)

// New returns an empty Index for a language or locale code ("en", "de-DE"). Unknown languages use English rules.
func New(lang string, cfg Config) (*Index, error) {
	cfg = cfg.withDefaults()
	l := languageFor(lang)

	var (
		ret retriever
		err error
	)

	switch cfg.Retriever {
	case RetrieverInverted:
		ret = newInvertedRetriever(l)
	case RetrieverTrigram:
		ret = newTrigramRetriever()
	default:
		err = fmt.Errorf("match: unknown retriever %q", cfg.Retriever)
	}

	if err != nil {
		return nil, err
	}

	return &Index{
		lang:  l,
		cfg:   cfg,
		ret:   ret,
		docs:  make(map[string]*entry),
		exact: make(map[string]map[string]struct{}),
	}, nil
}

// Language returns the code of the language whose rules the index matches with ("en" for an unknown language).
func (ix *Index) Language() string { return ix.lang.code }

// Normalize returns the query form of s for this index's language.
func (ix *Index) Normalize(s string) string {
	return Normalize(ix.lang.code, s)
}

// Upsert adds docs, replacing any with the same ID.
func (ix *Index) Upsert(docs ...Doc) error {
	entries := make([]*entry, 0, len(docs))

	for _, d := range docs {
		if d.ID == "" {
			return errors.New("match: doc without ID")
		}

		entries = append(entries, ix.lang.newEntry(d))
	}

	ix.writeMu.Lock()
	defer ix.writeMu.Unlock()

	if ix.isClosed() {
		return ErrClosed
	}

	if err := ix.ret.upsert(entries); err != nil {
		return err
	}

	ix.mu.Lock()
	defer ix.mu.Unlock()

	for _, e := range entries {
		ix.unlink(e.doc.ID)
		ix.docs[e.doc.ID] = e

		for i := range e.aliases {
			a := &e.aliases[i]
			if a.derived {
				continue
			}

			ids := ix.exact[a.norm]
			if ids == nil {
				ids = make(map[string]struct{}, 1)
				ix.exact[a.norm] = ids
			}

			ids[e.doc.ID] = struct{}{}
		}
	}

	return nil
}

// Delete removes docs by ID. Unknown IDs are ignored.
func (ix *Index) Delete(ids ...string) error {
	ix.writeMu.Lock()
	defer ix.writeMu.Unlock()

	if ix.isClosed() {
		return ErrClosed
	}

	if err := ix.ret.remove(ids); err != nil {
		return err
	}

	ix.mu.Lock()
	defer ix.mu.Unlock()

	for _, id := range ids {
		ix.unlink(id)
		delete(ix.docs, id)
	}

	return nil
}

// Callers hold mu.
func (ix *Index) unlink(id string) {
	old, ok := ix.docs[id]
	if !ok {
		return
	}

	for i := range old.aliases {
		a := &old.aliases[i]
		if ids := ix.exact[a.norm]; ids != nil {
			delete(ids, id)

			if len(ids) == 0 {
				delete(ix.exact, a.norm)
			}
		}
	}
}

// Len returns the number of Docs.
func (ix *Index) Len() int {
	ix.mu.RLock()
	defer ix.mu.RUnlock()

	return len(ix.docs)
}

// Close releases the index. Further calls fail with ErrClosed.
func (ix *Index) Close() error {
	ix.writeMu.Lock()
	defer ix.writeMu.Unlock()

	ix.mu.Lock()
	if ix.closed {
		ix.mu.Unlock()

		return nil
	}

	ix.closed = true
	ix.mu.Unlock()

	return ix.ret.close()
}

func (ix *Index) isClosed() bool {
	ix.mu.RLock()
	defer ix.mu.RUnlock()

	return ix.closed
}

// Search ranks the Docs against q.
func (ix *Index) Search(ctx context.Context, q Query) (Result, error) {
	toks, spelled, article := ix.lang.normalizeArticle(q.Text, false)
	qf := ix.lang.newForm(toks, spelled)
	qf.article = article
	res := Result{Query: q.Text, Normalized: qf.norm, AskScore: ix.cfg.AskScore}

	if len(qf.toks) == 0 {
		return res, nil
	}

	if ix.isClosed() {
		return res, ErrClosed
	}

	yq := yearQuery(ix.lang, &qf)

	ids, err := ix.ret.candidates(ctx, &qf, q.Kinds, ix.cfg.CandidatePool)
	if err != nil {
		return res, err
	}

	entries := ix.lookup(ids, qf.norm, yq, q.Resolved)
	names := ix.resolvedNames(q.Resolved)

	if err := ctx.Err(); err != nil {
		return res, err
	}

	cands := make([]Candidate, 0, len(entries))
	exact := make(map[string]bool)
	literal := make(map[string]bool)
	soundAlike := make(map[string]bool)
	numbersDiffer := make(map[string]bool)
	native := make(map[string]bool)

	// plain is every candidate as its names alone score it, without the native aliases, and plainExact the Docs one of those names matches exactly.
	var plain []Candidate

	plainExact := make(map[string]bool)

	for _, e := range entries {
		if len(q.Kinds) > 0 && !slices.Contains(q.Kinds, e.doc.Kind) {
			continue
		}

		best, own := ix.scoreEntry(&qf, e)
		if yq != nil && e.doc.Year == yq.year {
			s, o := ix.scoreEntry(&yq.rest, e)
			if s.score > best.score {
				best = s
			}

			if o.score > own.score {
				own = o
			}
		}

		// The value Alexa resolved the request to names this Doc: it scores against that name, discounted, keeping what was heard's verdict on numbers.
		for i := range names[e.doc.ID] {
			s, o := ix.scoreEntry(&names[e.doc.ID][i], e)
			if s.score*resolvedNameFactor > best.score {
				best = scored{score: s.score * resolvedNameFactor, numbersDiffer: best.numbersDiffer, native: s.native, bd: s.bd}
			}

			if o.score*resolvedNameFactor > own.score {
				own = scored{score: o.score * resolvedNameFactor, numbersDiffer: own.numbersDiffer, bd: o.bd}
			}
		}

		if best.exact {
			exact[e.doc.ID] = true
		}

		if best.literal {
			literal[e.doc.ID] = true
		}

		if best.soundAlike {
			soundAlike[e.doc.ID] = true
		}

		if best.numbersDiffer {
			numbersDiffer[e.doc.ID] = true
		}

		boost := min(max(e.doc.Boost+q.Hints[e.doc.ID], 0), ix.cfg.MaxBoost)
		best.bd.Boost = boost

		cands = append(cands, Candidate{Doc: e.doc, Score: min(best.score+boost, 1), Breakdown: best.bd})

		if best.native {
			native[e.doc.ID] = true
		}

		if ix.lang.native != nil {
			if own.exact {
				plainExact[e.doc.ID] = true
			}

			plain = append(plain, Candidate{Doc: e.doc, Score: min(own.score+boost, 1)})
		}
	}

	slices.SortFunc(cands, func(a, b Candidate) int { return compareCandidates(a, b, exact, literal) })
	cands, copies := withoutCopies(cands, exact)

	// Among exact matches, those that also start with the request's articles are what was named: "the odyssey" plays The Odyssey rather than asking about Odyssey.
	exactDocs, literalDocs := len(exact), 0
	for _, c := range cands {
		if exact[c.Doc.ID] && literal[c.Doc.ID] {
			literalDocs++
		}
	}

	if literalDocs > 0 {
		exactDocs = literalDocs
	}

	cfg := ix.cfg
	if ix.lang.soundAlikeLead && len(cands) > 0 && soundAlike[cands[0].Doc.ID] {
		cfg.TieMargin = max(cfg.TieMargin, cfg.PlayMargin)
	}

	if len(cands) > 0 && native[cands[0].Doc.ID] && !exact[cands[0].Doc.ID] {
		// A native alias is a guess at how the recogniser spells the name, so a title it puts on top plays only when it scores well and clearly leads, and is asked about only when it scores well enough to be likely.
		cfg.TieMargin = max(cfg.TieMargin, cfg.PlayMargin)
		cfg.PlayMarginScore = max(cfg.PlayMarginScore, cfg.PlayScore)
		cfg.AskScore = max(cfg.AskScore, nativeAskScore)
	}

	res.Decision, res.Margin = cfg.decide(cands, exactDocs)
	res.AskScore = cfg.AskScore

	// Native aliases only add to what a title's own names find: whatever those would play, plays.
	if res.Decision != DecisionPlay && len(plain) > 0 {
		slices.SortFunc(plain, func(a, b Candidate) int { return compareCandidates(a, b, plainExact, nil) })
		plain, _ = withoutCopies(plain, plainExact)

		switch d, _ := ix.cfg.decide(plain, len(plainExact)); {
		case d == DecisionPlay && plain[0].Doc.ID == cands[0].Doc.ID:
			res.Decision = DecisionPlay
		case d == DecisionAsk && res.Decision == DecisionNotFound:
			res.Decision = DecisionAsk
		}
	}

	// A number the best title lacks is a missing sequel or another instalment: ask rather than start the wrong one.
	if res.Decision == DecisionPlay && numbersDiffer[cands[0].Doc.ID] {
		res.Decision = DecisionAsk
	}

	limit := q.Limit
	if limit <= 0 {
		limit = ix.cfg.Limit
	}

	res.Candidates = cands[:min(limit, len(cands))]
	preferCopies(res.Candidates, copies, q.Quality)

	return res, nil
}

// scoreEntry returns the best score of any of the entry's aliases, and the best of those that are not native aliases.
func (ix *Index) scoreEntry(q *form, e *entry) (best, own scored) {
	best, own = scored{score: -1}, scored{score: -1}

	for i := range e.aliases {
		a := &e.aliases[i]

		floor := best.score
		if !a.native {
			floor = own.score
		}

		s := ix.scoreAlias(q, a, floor)
		if s.score > best.score {
			best = s
		}

		if !a.native && s.score > own.score {
			own = s
		}
	}

	return best, own
}

// compareCandidates orders candidates by score, an exact match first among equals and one named with the request's articles (literal) first among those, then by title and ID.
func compareCandidates(a, b Candidate, exact, literal map[string]bool) int {
	return cmp.Or(
		cmp.Compare(b.Score, a.Score),
		compareBool(exact[b.Doc.ID], exact[a.Doc.ID]),
		compareBool(literal[b.Doc.ID], literal[a.Doc.ID]),
		cmp.Compare(a.Doc.Title, b.Doc.Title),
		cmp.Compare(a.Doc.ID, b.Doc.ID),
	)
}

func yearQuery(l *language, q *form) *yearQ {
	n := len(q.toks)
	if n < 2 || len(q.toks[n-1]) != 4 {
		return nil
	}

	y, err := strconv.Atoi(q.toks[n-1])
	if err != nil || y < 1880 || y > 2100 {
		return nil
	}

	// A word that joins the year to the title ("the odyssey from 2026") goes with it.
	rest := q.toks[:n-1]
	if len(rest) > 1 && l.yearJoins[rest[len(rest)-1]] {
		rest = rest[:len(rest)-1]
	}

	f := l.newForm(rest, "")
	f.article = q.article

	return &yearQ{year: y, rest: f}
}

// resolvedNames is the query form of each resolved value's name, by Doc ID.
func (ix *Index) resolvedNames(res []Resolved) map[string][]form {
	var out map[string][]form

	for _, r := range res {
		if r.Name == "" {
			continue
		}

		f := ix.lang.newForm(ix.lang.normalizeSpelled(r.Name, false))
		if len(f.toks) == 0 {
			continue
		}

		if out == nil {
			out = make(map[string][]form, len(res))
		}

		out[r.ID] = append(out[r.ID], f)
	}

	return out
}

// lookup resolves candidate IDs plus every exact match of norm (or of the year-less query for Docs from that year) and every resolved Doc, deduplicated. Entries are immutable, so they stay valid after the lock is released.
func (ix *Index) lookup(ids []string, norm string, yq *yearQ, res []Resolved) []*entry {
	ix.mu.RLock()
	defer ix.mu.RUnlock()

	seen := make(map[string]bool, len(ids))
	out := make([]*entry, 0, len(ids)+1)

	add := func(id string, year int) {
		if seen[id] {
			return
		}

		if e, ok := ix.docs[id]; ok && (year == 0 || e.doc.Year == year) {
			seen[id] = true
			out = append(out, e)
		}
	}

	for id := range ix.exact[norm] {
		add(id, 0)
	}

	if yq != nil {
		for id := range ix.exact[yq.rest.norm] {
			add(id, yq.year)
		}
	}

	for _, r := range res {
		add(r.ID, 0)
	}

	for _, id := range ids {
		add(id, 0)
	}

	return out
}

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

// withoutCopies drops each candidate that is another copy of a better one: the same kind, title and year, as when a library holds a film twice. Asking which of two identical titles was meant can't be answered, so the first copy stands for both until preferCopies chooses which to play. exact forgets the copies dropped, and copies maps each candidate kept to the copies it stands for.
func withoutCopies(cands []Candidate, exact map[string]bool) ([]Candidate, map[string][]Doc) {
	type key struct {
		kind  media.Kind
		title string
		year  int
	}

	seen := make(map[key]string, len(cands))
	copies := map[string][]Doc{}
	out := cands[:0]

	for _, c := range cands {
		k := key{c.Doc.Kind, strings.ToLower(strings.TrimSpace(c.Doc.Title)), c.Doc.Year}
		if first, ok := seen[k]; ok {
			delete(exact, c.Doc.ID)
			copies[first] = append(copies[first], c.Doc)

			continue
		}

		seen[k] = c.Doc.ID
		out = append(out, c)
	}

	return out, copies
}

// preferCopies swaps each candidate standing for copies of a title for the copy to play, as media.BestCopy chooses it, noting where another copy stopped further along. The score stays the title's.
func preferCopies(cands []Candidate, copies map[string][]Doc, prefer media.Quality) {
	for i := range cands {
		others := copies[cands[i].Doc.ID]
		if len(others) == 0 {
			continue
		}

		docs := append([]Doc{cands[i].Doc}, others...)
		cs := make([]media.Copy, len(docs))

		for j := range docs {
			cs[j] = docs[j].Copy
		}

		best := media.BestCopy(prefer, cs)
		cands[i].Doc = docs[best]

		if furthest := media.FurthestResume(cs); furthest > cs[best].Resume {
			cands[i].From = furthest
		}
	}
}
