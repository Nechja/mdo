package code

import (
	"mdoffice/internal/core/buffer"
	cc "mdoffice/internal/core/code"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

type panelMode int

const (
	modeSearch panelMode = iota
	modeReferences
)

type resultsPanel struct {
	p       *Plugin
	mode    panelMode
	input   *widget.Input
	opts    cc.SearchOptions
	list    resultList
	status  string
	problem string
	running bool
	title   string
	origin  string
}

func (p *Plugin) registerResults() {
	r := &resultsPanel{p: p, input: widget.NewInput()}
	r.list.reset()
	r.input.Placeholder = "Search the project"
	r.input.OnChange = func(string) { p.searchSoon() }
	r.input.OnPress = r.openSelectedOrFirst
	p.results = r
	p.h.AddCommand(plugin.Command{
		ID: "code.next-result", Title: "Next Search Result", Category: "Go", Keys: []string{"f4"}, Scope: plugin.ScopeEditor,
		Enabled: func() bool { return r.list.total > 0 }, Run: func() { r.step(1) },
	})
	p.h.AddCommand(plugin.Command{
		ID: "code.previous-result", Title: "Previous Search Result", Category: "Go", Keys: []string{"shift+f4"}, Scope: plugin.ScopeEditor,
		Enabled: func() bool { return r.list.total > 0 }, Run: func() { r.step(-1) },
	})
	p.h.AddCommand(plugin.Command{
		ID: "code.results-panel", Title: "Search Results Panel", Category: "View",
		Checked: func() bool { return p.h.PanelVisible(resultsPanelID) },
		Run: func() {
			if p.h.PanelVisible(resultsPanelID) {
				p.h.HidePanel(resultsPanelID)
				p.h.FocusEditor()
				return
			}
			p.showResults()
		},
	})
}

func (r *resultsPanel) unrelatedTo(d plugin.Document) bool {
	if r.mode != modeReferences || d == nil || d.Path() == "" || d.Path() == r.origin {
		return false
	}
	for _, g := range r.list.groups {
		if g.path == d.Path() {
			return false
		}
	}
	return true
}

func (p *Plugin) dropStaleReferences(d plugin.Document) {
	if p.docked && p.h.PanelVisible(resultsPanelID) && p.results.unrelatedTo(d) {
		p.h.HidePanel(resultsPanelID)
	}
}

func (p *Plugin) showResults() {
	if !p.docked {
		p.docked = true
		p.h.AddPanel(plugin.Panel{ID: resultsPanelID, Title: "Search", Icon: icons.Search, Dock: plugin.DockBottom, Order: 30, Component: p.results})
	}
	p.h.FocusPanel(resultsPanelID)
}

func (r *resultsPanel) header() int {
	if r.mode == modeSearch {
		return 2
	}
	return 1
}

func (r *resultsPanel) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	surface := c.Style(theme.Sidebar)
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	c.Clear(surface)
	if r.mode == modeSearch {
		r.drawSearchRow(c.Sub(draw.Rect{W: w, H: 1}), focused)
		if h > 1 {
			c.TextTruncated(1, 1, w-2, r.summary(), muted)
		}
	} else {
		c.TextTruncated(1, 0, w-2, r.summary(), c.StyleOn(theme.Text, theme.Sidebar).With(draw.Bold))
	}
	top := r.header()
	if h > top {
		r.list.draw(c.Sub(draw.Rect{Y: top, W: w, H: h - top}), r.p, focused, r.open)
		if len(r.list.rows) == 0 && r.mode == modeSearch && r.input.Value() == "" {
			c.TextTruncated(1, top, w-2, r.emptyHint(), muted)
		}
	}
}

func (r *resultsPanel) emptyHint() string {
	return "Type to search every file in the project · Alt+C case · Alt+W word · Alt+R regex · Enter opens"
}

func (r *resultsPanel) drawSearchRow(c draw.Canvas, focused bool) {
	w := c.Width()
	toggles := []struct {
		label string
		on    bool
		flip  func()
	}{
		{"Aa", r.opts.CaseSensitive, func() { r.opts.CaseSensitive = !r.opts.CaseSensitive }},
		{"ab", r.opts.WholeWord, func() { r.opts.WholeWord = !r.opts.WholeWord }},
		{".*", r.opts.Regex, func() { r.opts.Regex = !r.opts.Regex }},
	}
	right := w - 1
	for i := len(toggles) - 1; i >= 0; i-- {
		t := toggles[i]
		label := " " + t.label + " "
		lw := draw.TextWidth(label)
		if right-lw < 20 {
			break
		}
		st := c.StyleOn(theme.TextMuted, theme.Sidebar)
		if t.on {
			st = c.Style(theme.ButtonFocused)
		}
		right -= lw
		c.Text(right, 0, label, st)
		flip := t.flip
		c.OnMouse(draw.Rect{X: right, W: lw, H: 1}, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				flip()
				r.p.searchNow()
			}
		})
		right--
	}
	icon := c.Icon(icons.Search) + " "
	x := 1 + c.Text(1, 0, icon, c.StyleOn(theme.TextMuted, theme.Sidebar))
	r.input.Draw(c.Sub(draw.Rect{X: x, W: max(0, right-x), H: 1}), focused)
}

func (r *resultsPanel) summary() string {
	if r.problem != "" {
		return r.problem
	}
	s := r.status
	if r.running {
		if s != "" {
			s += " · "
		}
		s += "searching…"
	}
	if r.mode == modeReferences && r.title != "" {
		return r.title + " — " + s
	}
	return s
}

func (r *resultsPanel) HandleKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "f4":
		r.p.stepResults(1)
		return true
	case "shift+f4":
		r.p.stepResults(-1)
		return true
	}
	if r.mode == modeSearch && e.Key == "esc" {
		r.p.h.HidePanel(resultsPanelID)
		return true
	}
	if r.mode == modeReferences {
		switch e.Key {
		case "alt+left":
			r.p.goBack()
			return true
		case "alt+right":
			r.p.goForward()
			return true
		}
	}
	if r.mode == modeSearch {
		switch e.Key {
		case "alt+c":
			r.opts.CaseSensitive = !r.opts.CaseSensitive
			r.p.searchNow()
			return true
		case "alt+w":
			r.opts.WholeWord = !r.opts.WholeWord
			r.p.searchNow()
			return true
		case "alt+r":
			r.opts.Regex = !r.opts.Regex
			r.p.searchNow()
			return true
		}
		switch e.Key {
		case "down", "up", "pgdown", "pgup", "ctrl+home", "ctrl+end":
			return r.list.handleKey(e, r.open)
		case "enter":
			r.openSelectedOrFirst()
			return true
		}
		return r.input.HandleKey(e)
	}
	return r.list.handleKey(e, r.open)
}

func (r *resultsPanel) HandlePaste(text string) bool {
	if r.mode != modeSearch {
		return false
	}
	return r.input.HandlePaste(text)
}

func (r *resultsPanel) CopyText(cut bool) (string, bool) {
	if r.mode != modeSearch {
		return "", false
	}
	return r.input.CopyText(cut)
}

func (r *resultsPanel) HandleMouse(plugin.MouseEvent) bool { return false }

func (r *resultsPanel) openSelectedOrFirst() {
	row, ok := r.list.current()
	if !ok || row.kind != rowHit {
		i := r.list.firstHit()
		if i < 0 {
			return
		}
		r.list.selected, r.list.reveal = i, true
		row = r.list.rows[i]
	}
	if row.kind == rowFile {
		r.list.toggle(row.group, !r.list.groups[row.group].collapsed)
		return
	}
	r.open(row)
}

func (r *resultsPanel) open(row listRow) {
	if row.kind != rowHit {
		return
	}
	g := r.list.groups[row.group]
	m := g.matches[row.match]
	rng := buffer.Range{Start: buffer.Pos{Line: m.line}, End: buffer.Pos{Line: m.line}}
	if len(m.ranges) > 0 {
		rng.Start.Col, rng.End.Col = m.ranges[0][0], m.ranges[0][1]
	}
	r.p.jump(g.path, rng, r.landing())
}

func (r *resultsPanel) landing() landing {
	if r.mode == modeReferences {
		return landOnName
	}
	return landSelected
}

func (r *resultsPanel) step(delta int) {
	i := r.list.nextHit(r.list.selected, delta)
	if i < 0 {
		return
	}
	r.list.selected, r.list.reveal = i, true
	r.open(r.list.rows[i])
	total, index := r.list.total, 0
	for k := 0; k <= i; k++ {
		if r.list.rows[k].kind == rowHit {
			index++
		}
	}
	r.p.h.SetStatusMessage("Result " + itoa(index) + " of " + itoa(total))
}
