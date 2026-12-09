package proofing

import (
	"fmt"
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	panelIcon       = icons.Warning
	maxExcerptWidth = 22
	keyHints        = "Enter jump · F fix · A add · D dismiss · Tab filter"
)

type filter int

const (
	filterAll filter = iota
	filterSpelling
	filterGrammar
	filterCode
	filterCount
)

func (f filter) label() string {
	switch f {
	case filterSpelling:
		return "Spelling"
	case filterGrammar:
		return "Grammar"
	case filterCode:
		return "Code"
	}
	return "All"
}

var filterOf = map[Kind]filter{Spelling: filterSpelling, Grammar: filterGrammar, Code: filterCode}

func (f filter) admits(k Kind) bool {
	return f == filterAll || filterOf[k] == f
}

func (p *panel) offered(f filter) bool {
	return f != filterCode || p.counts[filterCode] > 0 || p.filter == filterCode
}

type panel struct {
	hub      *Hub
	list     *widget.List
	filter   filter
	shown    []Problem
	counts   [filterCount]int
	docID    int
	revision uint64
	version  uint64
	fresh    bool
	refilter bool
}

func newPanel(hub *Hub) *panel {
	p := &panel{hub: hub, list: widget.NewList()}
	p.list.AcceptOnClick = true
	p.list.OnAccept = p.jump
	return p
}

func (p *panel) refresh() {
	h := p.hub.host
	d := h.ActiveDocument()
	if d == nil {
		p.shown, p.counts, p.fresh = nil, [filterCount]int{}, false
		p.list.EmptyText = "No document is open"
		p.list.SetRows(nil)
		return
	}
	revision, version := p.hub.revision(), d.Buffer().Version()
	if p.fresh && p.docID == d.ID() && p.revision == revision && p.version == version {
		return
	}
	previous, had := p.selected()
	had = had && p.docID == d.ID() && !p.refilter
	p.docID, p.revision, p.version, p.fresh, p.refilter = d.ID(), revision, version, true, false
	all := p.hub.Problems(d)
	p.counts = [filterCount]int{filterAll: len(all)}
	p.shown = p.shown[:0]
	for _, problem := range all {
		p.counts[filterOf[problem.Kind]]++
		if p.filter.admits(problem.Kind) {
			p.shown = append(p.shown, problem)
		}
	}
	p.list.EmptyText = p.emptyText()
	p.list.SetRows(p.rows())
	if had {
		p.list.SetSelected(successor(p.shown, previous))
	}
}

func sameProblem(a, b Problem) bool {
	return a.Kind == b.Kind && a.Excerpt == b.Excerpt && a.Message == b.Message
}

func distance(a, b Problem) int {
	lines := a.Range.Start.Line - b.Range.Start.Line
	cols := a.Range.Start.Col - b.Range.Start.Col
	return max(lines, -lines)<<16 + max(cols, -cols)
}

func successor(shown []Problem, previous Problem) int {
	best, bestDistance := -1, 0
	for i, problem := range shown {
		if !sameProblem(problem, previous) {
			continue
		}
		if d := distance(problem, previous); best < 0 || d < bestDistance {
			best, bestDistance = i, d
		}
	}
	if best >= 0 {
		return best
	}
	for i, problem := range shown {
		if problem.Range.Start.Compare(previous.Range.Start) >= 0 {
			return i
		}
	}
	return len(shown) - 1
}

func (p *panel) emptyText() string {
	switch p.filter {
	case filterSpelling:
		return "No spelling problems"
	case filterGrammar:
		return "No grammar problems"
	case filterCode:
		return "No code problems"
	}
	return "No problems in this document"
}

func (p *panel) rows() []widget.Row {
	ic := p.hub.host.Icons()
	excerptWidth, lineWidth := 0, 1
	for _, problem := range p.shown {
		excerptWidth = max(excerptWidth, min(maxExcerptWidth, draw.TextWidth(problem.Excerpt)))
		lineWidth = max(lineWidth, len(fmt.Sprint(problem.Range.Start.Line+1)))
	}
	rows := make([]widget.Row, len(p.shown))
	for i, problem := range p.shown {
		excerpt := draw.Truncate(strings.ReplaceAll(problem.Excerpt, "\n", " "), excerptWidth, ic.Glyph(icons.Ellipsis))
		excerpt += strings.Repeat(" ", max(0, excerptWidth-draw.TextWidth(excerpt)))
		arrow := ic.Glyph(icons.ChevronRight)
		detail := problem.Message
		switch {
		case problem.Suggestion != "":
			detail += " " + arrow + " " + problem.Suggestion
		case problem.removes():
			detail += " " + arrow + " remove"
		}
		glyph := icons.Warning
		switch problem.Kind {
		case Grammar:
			glyph = icons.Info
		case Code:
			glyph = icons.Error
		}
		rows[i] = widget.Row{
			Icon:   ic.Glyph(glyph),
			Label:  fmt.Sprintf("%*d  %s", lineWidth, problem.Range.Start.Line+1, excerpt),
			Detail: detail,
		}
	}
	return rows
}

func (p *panel) stepFilter(direction filter) {
	next := p.filter
	for {
		next = (next + direction + filterCount) % filterCount
		if p.offered(next) {
			p.setFilter(next)
			return
		}
	}
}

func (p *panel) setFilter(f filter) {
	p.filter = (f + filterCount) % filterCount
	p.fresh, p.refilter = false, true
	p.list.SetSelected(0)
}

func (p *panel) selected() (Problem, bool) {
	i := p.list.Selected()
	if i < 0 || i >= len(p.shown) {
		return Problem{}, false
	}
	return p.shown[i], true
}

func (p *panel) document() plugin.Document {
	d := p.hub.host.ActiveDocument()
	if d == nil || d.ID() != p.docID {
		return nil
	}
	return d
}

func (p *panel) jump(index int) {
	d := p.document()
	if d == nil || index < 0 || index >= len(p.shown) {
		return
	}
	p.hub.reveal(d, p.shown[index])
}

func (p *panel) fix() {
	h := p.hub.host
	d := p.document()
	problem, ok := p.selected()
	if d == nil || !ok {
		return
	}
	if !problem.HasFix || !problem.source.Fix(d, problem) {
		message := "No suggestions for “" + problem.Excerpt + "”"
		if _, ok := problem.source.(DictionarySource); ok {
			message += " · A adds it to the dictionary"
		}
		h.SetStatusMessage(message)
		return
	}
	p.fresh = false
}

func (p *panel) addToDictionary() {
	d := p.document()
	problem, ok := p.selected()
	if d == nil || !ok {
		return
	}
	source, ok := problem.source.(DictionarySource)
	if !ok {
		p.hub.host.SetStatusMessage("Only spelling problems can be added to the dictionary")
		return
	}
	if source.AddToDictionary(d, problem) {
		p.fresh = false
	}
}

func (p *panel) dismiss() {
	d := p.document()
	problem, ok := p.selected()
	if d == nil || !ok {
		return
	}
	problem.source.Dismiss(d, problem)
	p.fresh = false
}

func (p *panel) Draw(c draw.Canvas, focused bool) {
	p.refresh()
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	p.drawFilters(c.Sub(draw.Rect{W: w, H: 1}), focused)
	if h > 1 {
		p.list.Draw(c.Sub(draw.Rect{Y: 1, W: w, H: h - 1}), focused)
	}
}

func (p *panel) drawFilters(c draw.Canvas, focused bool) {
	surface := c.Style(theme.Sidebar)
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	c.Clear(surface)
	x := 1
	for f := filterAll; f < filterCount; f++ {
		if !p.offered(f) {
			continue
		}
		label := fmt.Sprintf(" %s %d ", f.label(), p.counts[f])
		st := muted
		if f == p.filter {
			st = c.Style(theme.SidebarItemSelected)
			if !focused {
				st = c.StyleOn(theme.Text, theme.Sidebar).With(draw.Bold)
			}
		}
		width := draw.TextWidth(label)
		if x+width > c.Width() {
			break
		}
		c.Text(x, 0, label, st)
		choice := f
		c.OnMouse(draw.Rect{X: x, W: width, H: 1}, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				p.setFilter(choice)
			}
		})
		x += width + 1
	}
	hints := c.Icons().Label(keyHints)
	if hintWidth := draw.TextWidth(hints); focused && x+hintWidth+2 <= c.Width() {
		c.TextRight(c.Width()-1, 0, hints, muted)
	}
}

func (p *panel) HandleKey(e plugin.KeyEvent) bool {
	switch {
	case e.Key == "tab":
		p.stepFilter(1)
	case e.Key == "shift+tab":
		p.stepFilter(-1)
	case e.Text == "f" || e.Text == "F":
		p.fix()
	case e.Text == "a" || e.Text == "A":
		p.addToDictionary()
	case e.Text == "d" || e.Text == "D" || e.Key == "delete":
		p.dismiss()
	case e.Text == "1" || e.Text == "2" || e.Text == "3" || (e.Text == "4" && p.offered(filterCode)):
		p.setFilter(filter(e.Text[0] - '1'))
	default:
		p.refresh()
		return p.list.HandleKey(e)
	}
	return true
}

func (p *panel) HandleMouse(plugin.MouseEvent) bool { return false }
