package grammar

import (
	"sort"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/proofing"
)

type issue struct {
	rng         buffer.Range
	original    string
	message     string
	replacement string
}

func (i issue) key() string { return i.original + "\x00" + i.message + "\x00" + i.replacement }

func (i issue) problem() proofing.Problem {
	return proofing.Problem{
		Kind: proofing.Grammar, Range: i.rng, Excerpt: i.original,
		Message: i.message, Suggestion: i.replacement, HasFix: i.replacement != i.original,
	}
}

type ownEdit struct {
	docID            int
	line, start, end int
	delta            int
}

type docIssues struct {
	issues    []issue
	dismissed map[string]bool
	jobs      []*job
	dirty     bool
	dirtyFrom int
	dirtyTo   int
	checked   bool
}

func (p *Plugin) state(d plugin.Document) *docIssues {
	st := p.docs[d.ID()]
	if st == nil {
		st = &docIssues{dismissed: map[string]bool{}}
		p.docs[d.ID()] = st
	}
	return st
}

func shiftLine(line int, change buffer.Change) (int, bool) {
	switch {
	case line < change.FirstLine:
		return line, true
	case line > change.OldLastLine:
		return line + change.NewLastLine - change.OldLastLine, true
	}
	return 0, false
}

func untouchedInside(is issue, change buffer.Change, lineText func(int) string) bool {
	if lineText == nil || change.OldLastLine == change.FirstLine || change.OldLastLine != change.NewLastLine || is.rng.Start.Line != is.rng.End.Line {
		return false
	}
	line := lineText(is.rng.Start.Line)
	return is.rng.Start.Col <= is.rng.End.Col && is.rng.End.Col <= len(line) && line[is.rng.Start.Col:is.rng.End.Col] == is.original
}

func (st *docIssues) track(change buffer.Change, own *ownEdit, lineText func(int) string) {
	kept := st.issues[:0]
	for _, is := range st.issues {
		if own != nil && is.rng.Start.Line == own.line && is.rng.End.Line == own.line {
			switch {
			case is.rng.End.Col <= own.start:
			case is.rng.Start.Col >= own.end:
				is.rng.Start.Col += own.delta
				is.rng.End.Col += own.delta
			default:
				continue
			}
			kept = append(kept, is)
			continue
		}
		if untouchedInside(is, change, lineText) {
			kept = append(kept, is)
			continue
		}
		start, startOK := shiftLine(is.rng.Start.Line, change)
		end, endOK := shiftLine(is.rng.End.Line, change)
		if !startOK || !endOK || end-start != is.rng.End.Line-is.rng.Start.Line {
			continue
		}
		is.rng.Start.Line, is.rng.End.Line = start, end
		kept = append(kept, is)
	}
	st.issues = kept
	for _, j := range st.jobs {
		j.track(change)
	}
	if st.dirty {
		from, fromOK := shiftLine(st.dirtyFrom, change)
		to, toOK := shiftLine(st.dirtyTo, change)
		if !fromOK {
			from = change.FirstLine
		}
		if !toOK {
			to = change.NewLastLine
		}
		st.dirtyFrom, st.dirtyTo = min(from, change.FirstLine), max(to, change.NewLastLine)
		return
	}
	st.dirty, st.dirtyFrom, st.dirtyTo = true, change.FirstLine, change.NewLastLine
}

func (st *docIssues) clearLines(lines map[int]bool) {
	kept := st.issues[:0]
	for _, is := range st.issues {
		cleared := false
		for line := is.rng.Start.Line; line <= is.rng.End.Line; line++ {
			cleared = cleared || lines[line]
		}
		if !cleared {
			kept = append(kept, is)
		}
	}
	st.issues = kept
}

func (st *docIssues) sort() {
	sort.SliceStable(st.issues, func(i, j int) bool { return st.issues[i].rng.Start.Before(st.issues[j].rng.Start) })
}

func (st *docIssues) at(pos buffer.Pos) (issue, bool) {
	for _, is := range st.issues {
		if is.rng.Start.Compare(pos) <= 0 && pos.Compare(is.rng.End) <= 0 {
			return is, true
		}
	}
	return issue{}, false
}

func (st *docIssues) remove(target issue) {
	kept := st.issues[:0]
	for _, is := range st.issues {
		if is != target {
			kept = append(kept, is)
		}
	}
	st.issues = kept
}

func (p *Plugin) decorate(d plugin.Document, line int) plugin.LineDecorations {
	var out plugin.LineDecorations
	if !d.Markdown().IsMarkdown() {
		return out
	}
	st := p.docs[d.ID()]
	if st == nil || len(st.issues) == 0 {
		return out
	}
	first := sort.Search(len(st.issues), func(i int) bool { return st.issues[i].rng.End.Line >= line })
	for _, is := range st.issues[first:] {
		if is.rng.Start.Line > line {
			break
		}
		start, end := 0, len(d.Buffer().Line(line))
		if is.rng.Start.Line == line {
			start = is.rng.Start.Col
		}
		if is.rng.End.Line == line {
			end = min(end, is.rng.End.Col)
		}
		if start < end {
			out.Spans = append(out.Spans, plugin.SpanDecoration{Start: start, End: end, Role: theme.DiagGrammar, Priority: plugin.LayerGrammar})
		}
	}
	return out
}

func (p *Plugin) hover(d plugin.Document, pos buffer.Pos) (plugin.Hover, bool) {
	st := p.docs[d.ID()]
	if st == nil {
		return plugin.Hover{}, false
	}
	is, ok := st.at(pos)
	if !ok {
		return plugin.Hover{}, false
	}
	return p.hub.Hover(is.problem()), true
}

type source struct{ p *Plugin }

func (s source) Kind() proofing.Kind { return proofing.Grammar }

func (s source) Revision() uint64 { return s.p.revision }

func (s source) Problems(d plugin.Document) []proofing.Problem {
	st := s.p.docs[d.ID()]
	if st == nil {
		return nil
	}
	out := make([]proofing.Problem, len(st.issues))
	for i, is := range st.issues {
		out[i] = is.problem()
	}
	return out
}

func (s source) find(d plugin.Document, problem proofing.Problem) (issue, bool) {
	st := s.p.docs[d.ID()]
	if st == nil {
		return issue{}, false
	}
	for _, is := range st.issues {
		if is.rng == problem.Range && is.message == problem.Message {
			return is, true
		}
	}
	return issue{}, false
}

func (s source) Actions(d plugin.Document, problem proofing.Problem) []plugin.MenuItem {
	is, ok := s.find(d, problem)
	if !ok {
		return nil
	}
	return s.p.quickFixes(d, is)
}

func (s source) Fix(d plugin.Document, problem proofing.Problem) bool {
	is, ok := s.find(d, problem)
	return ok && s.p.apply(d, is)
}

func (s source) Dismiss(d plugin.Document, problem proofing.Problem) {
	if is, ok := s.find(d, problem); ok {
		s.p.dismiss(d, is)
	}
}

func fixTitle(is issue) string {
	if is.replacement == "" {
		return "Remove “" + is.original + "”"
	}
	return "Replace with “" + is.replacement + "”"
}

func (p *Plugin) quickFixes(d plugin.Document, is issue) []plugin.MenuItem {
	var items []plugin.MenuItem
	if is.replacement != is.original {
		items = append(items, plugin.MenuItem{Title: fixTitle(is), Primary: true, Run: func() { p.apply(d, is) }})
	}
	return append(items,
		plugin.MenuItem{Title: "Dismiss", Primary: len(items) == 0, Run: func() { p.dismiss(d, is) }},
		plugin.Separator(),
		plugin.CommandItem(FixAllCommand),
		plugin.CommandItem(DismissAllCommand),
	)
}

func (p *Plugin) contextMenu(ctx plugin.ContextInfo) []plugin.MenuItem {
	if ctx.Doc == nil {
		return nil
	}
	st := p.docs[ctx.Doc.ID()]
	if st == nil {
		return nil
	}
	is, ok := st.at(ctx.Pos)
	if !ok {
		return nil
	}
	return p.quickFixes(ctx.Doc, is)
}

func (p *Plugin) apply(d plugin.Document, is issue) bool {
	if is.replacement == is.original || d.Buffer().TextRange(is.rng) != is.original {
		return false
	}
	st := p.state(d)
	st.remove(is)
	if is.rng.Start.Line == is.rng.End.Line {
		p.own = &ownEdit{
			docID: d.ID(), line: is.rng.Start.Line, start: is.rng.Start.Col, end: is.rng.End.Col,
			delta: len(is.replacement) - len(is.original),
		}
	}
	err := proofing.Replace(d, is.rng, is.replacement)
	p.own = nil
	p.revision++
	if err != nil {
		p.h.Toast(plugin.ToastError, "Grammar: "+err.Error())
		return false
	}
	return true
}

func (p *Plugin) dismiss(d plugin.Document, is issue) {
	st := p.state(d)
	st.dismissed[is.key()] = true
	kept := st.issues[:0]
	for _, other := range st.issues {
		if other.key() != is.key() {
			kept = append(kept, other)
		}
	}
	st.issues = kept
	p.revision++
	p.h.SetStatusMessage("Dismissed: " + is.message)
}

func (p *Plugin) dismissAll() {
	d := p.h.ActiveDocument()
	if d == nil {
		return
	}
	st := p.state(d)
	count := len(st.issues)
	for _, is := range st.issues {
		st.dismissed[is.key()] = true
	}
	st.issues = nil
	p.revision++
	p.h.SetStatusMessage(plural(count, "grammar issue") + " dismissed")
}

func (p *Plugin) fixable(d plugin.Document) (edits []buffer.Edit, rest []issue) {
	st := p.docs[d.ID()]
	if st == nil {
		return nil, nil
	}
	b := d.Buffer()
	end := buffer.Pos{}
	for _, is := range st.issues {
		if is.replacement == is.original || is.rng.Start.Before(end) || b.TextRange(is.rng) != is.original {
			rest = append(rest, is)
			continue
		}
		edits = append(edits, buffer.Edit{Range: is.rng, Text: is.replacement})
		end = is.rng.End
	}
	return edits, rest
}

func (p *Plugin) fixAll() {
	d := p.h.ActiveDocument()
	if d == nil {
		return
	}
	edits, rest := p.fixable(d)
	if len(edits) == 0 {
		p.h.SetStatusMessage("No grammar fixes to apply")
		return
	}
	p.state(d).issues = rest
	err := d.Apply(edits)
	p.revision++
	if err != nil {
		p.h.Toast(plugin.ToastError, "Grammar: "+err.Error())
		return
	}
	p.h.SetStatusMessage(plural(len(edits), "grammar issue") + " fixed")
}
