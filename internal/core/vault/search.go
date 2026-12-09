package vault

import (
	"cmp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"mdoffice/internal/core/markdown"
)

type Span struct {
	Start, End int
}

type Hit struct {
	Line int

	Text   string
	Ranges []Span

	Heading bool
}

type SearchResult struct {
	Path  string
	Title string
	Score int

	TitleRanges []Span

	Hits []Hit

	TotalHits int
}

type SearchOptions struct {
	Limit int

	MaxHitsPerNote int
}

type query struct {
	terms     []string
	tags      []string
	paths     []string
	openTasks bool
}

func (q *query) phrase() string {
	if len(q.terms) < 2 {
		return ""
	}
	return strings.Join(q.terms, " ")
}

func (q *query) empty() bool { return len(q.terms)+len(q.tags)+len(q.paths) == 0 && !q.openTasks }

func parseQuery(s string) query {
	var q query

	s = strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
	for i := 0; i < len(s); {
		if s[i] == ' ' || s[i] == '\t' || s[i] == '\n' {
			i++
			continue
		}
		field := ""
		for _, f := range []string{"tag:", "path:", "task:"} {
			if len(s)-i >= len(f) && strings.EqualFold(s[i:i+len(f)], f) {
				field = f
				i += len(f)
				break
			}
		}
		var word string
		if i < len(s) && s[i] == '"' {
			end := strings.IndexByte(s[i+1:], '"')
			if end < 0 {
				word, i = s[i+1:], len(s)
			} else {
				word, i = s[i+1:i+1+end], i+end+2
			}
		} else {
			end := strings.IndexAny(s[i:], " \t\n")
			if end < 0 {
				end = len(s) - i
			}
			word, i = s[i:i+end], i+end
		}
		word = fold(word)
		switch field {
		case "tag:":
			if word = strings.Trim(strings.TrimPrefix(word, "#"), "/"); word != "" {
				q.tags = append(q.tags, word)
			}
		case "path:":
			if word != "" {
				q.paths = append(q.paths, word)
			}
		case "task:":
			q.openTasks = q.openTasks || word == "open"
		default:
			if strings.TrimSpace(word) != "" && !slices.Contains(q.terms, word) {
				q.terms = append(q.terms, word)
			}
		}
	}
	return q
}

const (
	scoreTitleTerm   = 50
	scoreNameTerm    = 20
	scoreHeadingHit  = 10
	scoreBodyHit     = 1
	maxHeadingHits   = 5
	maxBodyHits      = 20
	maxOccurrences   = 2000
	defaultLimit     = 100
	defaultHitsLimit = 20

	searchChunk = 256
)

func findAll(haystack, needle string) []Span {
	var out []Span
	for from := 0; from <= len(haystack)-len(needle); {
		i := strings.Index(haystack[from:], needle)
		if i < 0 {
			break
		}
		out = append(out, Span{from + i, from + i + len(needle)})
		from += i + len(needle)
	}
	return out
}

func mergeSpans(spans []Span) []Span {
	if len(spans) < 2 {
		return spans
	}
	slices.SortFunc(spans, func(a, b Span) int { return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End)) })
	out := spans[:1]
	for _, s := range spans[1:] {
		if last := &out[len(out)-1]; s.Start <= last.End {
			last.End = max(last.End, s.End)
		} else {
			out = append(out, s)
		}
	}
	return out
}

func (n *note) isHeadingLine(line int) bool {
	hs := n.doc.Headings
	i := sort.Search(len(hs), func(i int) bool { return hs[i].Line >= line })
	return i < len(hs) && hs[i].Line == line
}

func (n *note) score(q *query) (score int, ok bool) {
	for _, p := range q.paths {
		if !strings.Contains(n.relFold, p) {
			return 0, false
		}
	}
	for _, t := range q.tags {
		if !n.hasTag(t) {
			return 0, false
		}
	}
	if q.openTasks {
		lines := n.openTaskLines(q)
		return len(lines), len(lines) > 0
	}
	for _, t := range q.terms {
		inBody := foldContains(n.content, t)
		inTitle := strings.Contains(n.titleFold, t)
		switch {
		case inTitle:
			score += scoreTitleTerm
		case strings.Contains(n.base, t):
			score += scoreNameTerm
		case !inBody:
			return 0, false
		}
		if !inBody {
			continue
		}
		headingHits := 0
		for i := range n.doc.Headings {
			h := &n.doc.Headings[i]
			start := int(n.lineOff[h.Line])
			headingHits += foldCount(n.content[start:start+len(n.line(h.Line))], t)
		}

		total, want := 0, headingHits+maxBodyHits
		for from := 0; total < want; total++ {
			i := foldIndex(n.content[from:], t)
			if i < 0 {
				break
			}
			from += i + len(t)
		}
		score += min(headingHits, maxHeadingHits)*scoreHeadingHit + min(total-headingHits, maxBodyHits)*scoreBodyHit
	}
	if phrase := q.phrase(); phrase != "" && foldContains(n.content, phrase) {
		score += scoreTitleTerm * len(q.terms)
	}
	return score, true
}

func (n *note) openTaskLines(q *query) []int {
	var out []int
	for i := range n.lineCount() {
		line := n.line(i)
		if !markdown.OpenTask(line) {
			continue
		}
		all := true
		for _, t := range q.terms {
			all = all && foldContains(line, t)
		}
		if all {
			out = append(out, i)
		}
	}
	return out
}

func (n *note) taskDetail(q *query, score, maxHits int) SearchResult {
	res := SearchResult{Path: n.path, Title: n.title, Score: score}
	lines := n.openTaskLines(q)
	res.TotalHits = len(lines)
	if maxHits >= 0 && len(lines) > maxHits {
		lines = lines[:maxHits]
	}
	for _, line := range lines {
		text := n.line(line)
		var ranges []Span
		for _, t := range q.terms {
			for from := 0; ; {
				i := foldIndex(text[from:], t)
				if i < 0 {
					break
				}
				ranges = append(ranges, Span{from + i, from + i + len(t)})
				from += i + len(t)
			}
		}
		res.Hits = append(res.Hits, Hit{Line: line, Text: text, Ranges: mergeSpans(ranges)})
	}
	return res
}

func (n *note) detail(q *query, score, maxHits int) SearchResult {
	if q.openTasks {
		return n.taskDetail(q, score, maxHits)
	}
	res := SearchResult{Path: n.path, Title: n.title, Score: score}
	byLine := map[int][]Span{}
	weight := map[int]int{}
	for _, t := range q.terms {
		counted := map[int]bool{}
		res.TitleRanges = append(res.TitleRanges, findAll(n.titleFold, t)...)
		for from, count := 0, 0; count < maxOccurrences; count++ {
			i := foldIndex(n.content[from:], t)
			if i < 0 {
				break
			}
			start := from + i
			from = start + len(t)
			line := n.lineAt(start)
			col := start - int(n.lineOff[line])
			byLine[line] = append(byLine[line], Span{col, col + len(t)})
			if !counted[line] {
				counted[line] = true
				weight[line]++
			}
		}
	}
	if phrase := q.phrase(); phrase != "" {
		for line := range byLine {
			start := int(n.lineOff[line])
			if foldContains(n.content[start:start+len(n.line(line))], phrase) {
				weight[line]++
			}
		}
	}
	res.TitleRanges = mergeSpans(res.TitleRanges)
	res.TotalHits = len(byLine)
	lines := make([]int, 0, len(byLine))
	for line := range byLine {
		lines = append(lines, line)
	}
	slices.SortFunc(lines, func(a, b int) int { return cmp.Or(cmp.Compare(weight[b], weight[a]), cmp.Compare(a, b)) })
	if maxHits >= 0 && len(lines) > maxHits {
		lines = lines[:maxHits]
	}
	for _, line := range lines {
		res.Hits = append(res.Hits, Hit{Line: line, Text: n.line(line), Ranges: mergeSpans(byLine[line]), Heading: n.isHeadingLine(line)})
	}
	return res
}

func (v *Vault) Search(queryText string, opt SearchOptions) []SearchResult {
	q := parseQuery(queryText)
	if q.empty() {
		return nil
	}
	limit, maxHits := opt.Limit, opt.MaxHitsPerNote
	if limit == 0 {
		limit = defaultLimit
	}
	if maxHits == 0 {
		maxHits = defaultHitsLimit
	}

	v.mu.RLock()
	defer v.mu.RUnlock()
	type ranked struct {
		n     *note
		score int
	}
	notes := make([]*note, 0, len(v.notes))
	for _, n := range v.notes {
		notes = append(notes, n)
	}
	scan := func(part []*note) []ranked {
		var out []ranked
		for _, n := range part {
			if sc, ok := n.score(&q); ok {
				out = append(out, ranked{n, sc})
			}
		}
		return out
	}
	var found []ranked
	workers := min(runtime.GOMAXPROCS(0), 8, len(notes)/searchChunk)
	if workers < 2 {
		found = scan(notes)
	} else {
		parts := make([][]ranked, workers)
		var wg sync.WaitGroup
		size := (len(notes) + workers - 1) / workers
		for w := range workers {
			lo, hi := min(w*size, len(notes)), min((w+1)*size, len(notes))
			wg.Add(1)
			go func() {
				defer wg.Done()
				parts[w] = scan(notes[lo:hi])
			}()
		}
		wg.Wait()
		for _, part := range parts {
			found = append(found, part...)
		}
	}
	slices.SortFunc(found, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(b.score, a.score), b.n.modTime.Compare(a.n.modTime), strings.Compare(a.n.path, b.n.path))
	})
	if limit > 0 && len(found) > limit {
		found = found[:limit]
	}
	out := make([]SearchResult, len(found))
	for i, f := range found {
		out[i] = f.n.detail(&q, f.score, maxHits)
	}
	return out
}
