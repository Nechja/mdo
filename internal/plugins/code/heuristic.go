package code

import (
	"strings"

	"mdoffice/internal/core/buffer"
	cc "mdoffice/internal/core/code"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

const (
	symbolScore        = 100
	localBeforeBonus   = 5
	maxPerFile         = 20
	maxCandidates      = 400
	maxReferenceHits   = 5000
	referenceFileBytes = 4 << 20
)

type corpus struct {
	files    []string
	buffers  map[string][]string
	readFile func(string) ([]byte, error)
}

func (c corpus) lines(file string) ([]string, bool) {
	if lines, ok := c.buffers[file]; ok {
		return lines, true
	}
	data, err := c.readFile(file)
	if err != nil || len(data) > referenceFileBytes || cc.LooksBinary(data) {
		return nil, false
	}
	return cc.SplitLines(string(data)), true
}

func (p *Plugin) corpusFor(origin string, then func(corpus)) {
	buffers := p.openBuffers()
	readFile := p.h.FS().ReadFile
	want := family(origin)
	p.index.with(func(files []string) {
		var same []string
		for _, f := range files {
			if family(f) == want {
				same = append(same, f)
			}
		}
		for f := range buffers {
			if family(f) == want && !contains(same, f) {
				same = append(same, f)
			}
		}
		then(corpus{files: same, buffers: buffers, readFile: readFile})
	})
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (p *Plugin) heuristicDefinitions(q symbolQuery, done func([]cc.Candidate)) {
	local := localDefinitions(q)
	if q.qualifier == "" && hasSymbol(local) {
		done(cc.RankDefinitions(cc.DefinitionQuery{Name: q.name, Origin: q.path}, local))
		return
	}
	p.corpusFor(q.path, func(c corpus) {
		plugin.Async(p.h, func() ([]cc.Candidate, error) {
			found := append(local, projectDefinitions(q, c)...)
			return cc.RankDefinitions(cc.DefinitionQuery{Name: q.name, Qualifier: q.qualifier, Origin: q.path}, found), nil
		}, func(found []cc.Candidate, _ error) { done(found) })
	})
}

func hasSymbol(cs []cc.Candidate) bool {
	for _, c := range cs {
		if c.Score >= symbolScore {
			return true
		}
	}
	return false
}

func localDefinitions(q symbolQuery) []cc.Candidate {
	var out []cc.Candidate
	for _, s := range cc.Symbols(q.lang, q.lines) {
		if s.Name == q.name {
			out = append(out, cc.Candidate{Path: q.path, Pos: s.Select.Start, Text: lineAt(q.lines, s.Select.Start.Line), Score: symbolScore, Kind: s.Kind})
		}
	}
	if q.qualifier != "" {
		return out
	}
	for i, line := range q.lines {
		for _, col := range wordColumns(line, q.name) {
			score := cc.DefinitionScore(q.lang, line, q.name)
			if score <= 0 {
				continue
			}
			if i <= q.pos.Line {
				score += localBeforeBonus
			}
			out = append(out, cc.Candidate{Path: q.path, Pos: buffer.Pos{Line: i, Col: col}, Text: line, Score: score})
			break
		}
	}
	return out
}

func lineAt(lines []string, i int) string {
	if i >= 0 && i < len(lines) {
		return lines[i]
	}
	return ""
}

func wordColumns(line, name string) []int {
	var out []int
	from := 0
	for {
		i := strings.Index(line[from:], name)
		if i < 0 {
			return out
		}
		at := from + i
		if cc.WholeWordAt(line, at, at+len(name)) {
			out = append(out, at)
		}
		from = at + len(name)
	}
}

func projectDefinitions(q symbolQuery, c corpus) []cc.Candidate {
	var out []cc.Candidate
	for _, file := range c.files {
		if file == q.path {
			continue
		}
		lines, ok := c.lines(file)
		if !ok {
			continue
		}
		lang := ""
		perFile := 0
		for i, line := range lines {
			if !strings.Contains(line, q.name) {
				continue
			}
			cols := wordColumns(line, q.name)
			if len(cols) == 0 {
				continue
			}
			if lang == "" {
				lang = markdown.DetectLanguage(file, lineAt(lines, 0))
			}
			score := cc.DefinitionScore(lang, line, q.name)
			if score <= 0 {
				continue
			}
			out = append(out, cc.Candidate{Path: file, Pos: buffer.Pos{Line: i, Col: cols[0]}, Text: line, Score: score})
			if perFile++; perFile >= maxPerFile {
				break
			}
		}
		if len(out) >= maxCandidates {
			break
		}
	}
	return out
}

func (p *Plugin) referencesAtCursor() {
	d := p.activeCode()
	if d == nil {
		return
	}
	q, ok := p.queryAt(d, d.Buffer().Cursor())
	if !ok {
		p.h.SetStatusMessage("No symbol under the cursor")
		return
	}
	if keywordAt(d, q.at.Start) {
		p.h.SetStatusMessage("No references for a keyword")
		return
	}
	p.showReferences(q)
}

func keywordAt(d plugin.Document, at buffer.Pos) bool {
	for _, s := range d.Markdown().Line(at.Line) {
		if s.Start <= at.Col && at.Col < s.End {
			return s.Kind == markdown.KindCodeKeyword
		}
	}
	return false
}

func (p *Plugin) showReferences(q symbolQuery) {
	p.nav.refSeq++
	seq := p.nav.refSeq
	p.cancelSearch()
	r := p.results
	r.mode = modeReferences
	r.list.reset()
	r.title = "References to " + q.name
	r.origin = q.path
	r.problem, r.status, r.running = "", "", true
	p.showResults()
	done := p.h.Busy("Finding references to " + q.name)
	accept := func(groups []fileGroup, how string) {
		done()
		if seq != p.nav.refSeq || r.mode != modeReferences {
			return
		}
		r.running = false
		r.list.add(groups...)
		r.list.selected = r.list.firstHit()
		r.list.reveal = true
		r.status = plural(r.list.total, "reference") + " in " + plural(len(r.list.groups), "file") + " (" + how + ")"
		if r.list.total == 0 {
			r.status = "No references found (" + how + ")"
		}
		p.h.Redraw()
	}
	p.lsp.references(q, func(locs []cc.Location, served bool) {
		if served && len(locs) > 0 {
			accept(p.groupLocations(locs, q.name), "language server")
			return
		}
		p.corpusFor(q.path, func(c corpus) {
			plugin.Async(p.h, func() ([]fileGroup, error) { return textReferences(q, c), nil },
				func(groups []fileGroup, _ error) { accept(groups, "text search") })
		})
	})
}

func (p *Plugin) groupLocations(locs []cc.Location, name string) []fileGroup {
	buffers := p.openBuffers()
	var groups []fileGroup
	byFile := map[string]int{}
	for _, l := range locs {
		gi, ok := byFile[l.Path]
		if !ok {
			gi = len(groups)
			byFile[l.Path] = gi
			groups = append(groups, fileGroup{path: l.Path})
		}
		text := p.lineOf(buffers, l.Path, l.Range.Start.Line)
		end := l.Range.End.Col
		if l.Range.End.Line != l.Range.Start.Line || end <= l.Range.Start.Col {
			end = l.Range.Start.Col + len(name)
		}
		end = min(end, len(text))
		start := min(l.Range.Start.Col, end)
		groups[gi].matches = append(groups[gi].matches, match{line: l.Range.Start.Line, text: text, ranges: [][2]int{{start, end}}})
	}
	for i := range groups {
		sortMatches(groups[i].matches)
	}
	return groups
}

func sortMatches(ms []match) {
	for i := 1; i < len(ms); i++ {
		for j := i; j > 0 && ms[j].line < ms[j-1].line; j-- {
			ms[j], ms[j-1] = ms[j-1], ms[j]
		}
	}
}

func textReferences(q symbolQuery, c corpus) []fileGroup {
	files := append([]string{q.path}, c.files...)
	var groups []fileGroup
	total := 0
	seen := map[string]bool{}
	for _, file := range files {
		if seen[file] {
			continue
		}
		seen[file] = true
		var lines []string
		if file == q.path {
			lines = q.lines
		} else if l, ok := c.lines(file); ok {
			lines = l
		}
		g := fileGroup{path: file}
		for i, line := range lines {
			if !strings.Contains(line, q.name) {
				continue
			}
			cols := wordColumns(line, q.name)
			if len(cols) == 0 {
				continue
			}
			ranges := make([][2]int, len(cols))
			for k, col := range cols {
				ranges[k] = [2]int{col, col + len(q.name)}
			}
			g.matches = append(g.matches, match{line: i, text: line, ranges: ranges})
			total++
		}
		if len(g.matches) > 0 {
			groups = append(groups, g)
		}
		if total >= maxReferenceHits {
			break
		}
	}
	return groups
}
