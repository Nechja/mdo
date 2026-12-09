package code

import (
	"path"
	"strings"

	"mdoffice/internal/core/buffer"
	cc "mdoffice/internal/core/code"
	"mdoffice/internal/plugin"
)

const bigJumpLines = 10

type tracker struct {
	here   cc.Place
	expect cc.Place
}

func (p *Plugin) registerNavigation() {
	p.h.AddCommand(plugin.Command{
		ID: "code.go-to-definition", Title: "Go to Definition", Category: "Go", Keys: []string{"f12"},
		Scope: plugin.ScopeEditor, Enabled: p.codeActive, Run: func() { p.definitionAtCursor(false) },
	})
	p.h.AddCommand(plugin.Command{
		ID: "code.peek-definition", Title: "Peek Definition", Category: "Go", Keys: []string{"alt+f12"},
		Scope: plugin.ScopeEditor, Enabled: p.codeActive, Run: func() { p.definitionAtCursor(true) },
	})
	p.h.AddCommand(plugin.Command{
		ID: "code.find-references", Title: "Find All References", Category: "Go", Keys: []string{"shift+f12"},
		Scope: plugin.ScopeEditor, Enabled: p.codeActive, Run: p.referencesAtCursor,
	})
	p.h.AddCommand(plugin.Command{
		ID: "code.back", Title: "Back to Previous Location", Category: "Go", Keys: []string{"alt+left"},
		Scope: plugin.ScopeEditor, Enabled: p.canGoBack, Run: p.goBack,
	})
	p.h.AddCommand(plugin.Command{
		ID: "code.forward", Title: "Forward to Next Location", Category: "Go", Keys: []string{"alt+right"},
		Scope: plugin.ScopeEditor, Enabled: p.codeActive, Run: p.goForward,
	})
	p.h.AddClickHandler(p.ctrlClick)
	p.h.AddCursorListener(func(d plugin.Document) { p.track(d) })
	p.h.AddDocumentListener(func(e plugin.DocumentEvent) {
		switch e.Kind {
		case plugin.DocumentActivated:
			p.track(e.Doc)
			p.dropStaleReferences(e.Doc)
		case plugin.DocumentRenamed:
			if p.nav.tracker.here.Path != "" && p.nav.tracker.here.Path != e.Doc.Path() && p.h.ActiveDocument() == e.Doc {
				p.history.Rename(p.nav.tracker.here.Path, e.Doc.Path())
				p.nav.tracker.here.Path = e.Doc.Path()
			}
		}
	})
	p.h.AddContextMenu(plugin.ContextEditor, func(ctx plugin.ContextInfo) []plugin.MenuItem {
		if !isCode(ctx.Doc) {
			return nil
		}
		return []plugin.MenuItem{
			plugin.CommandItem("code.go-to-definition"),
			plugin.CommandItem("code.peek-definition"),
			plugin.CommandItem("code.find-references"),
			plugin.Separator(),
			plugin.CommandItem("code.copy-path-line"),
			plugin.CommandItem("git.toggle-blame"),
			plugin.Separator(),
		}
	})
	p.h.AddCommand(plugin.Command{
		ID: "code.copy-path-line", Title: "Copy Path:Line", Category: "File", Keywords: []string{"copy relative path", "line number", "reference"},
		Enabled: func() bool { d := p.h.ActiveDocument(); return d != nil && d.Path() != "" }, Run: p.copyPathLine,
	})
}

func (p *Plugin) copyPathLine() {
	d := p.h.ActiveDocument()
	if d == nil || d.Path() == "" {
		return
	}
	ref := p.rel(d.Path()) + ":" + itoa(d.Buffer().Cursor().Line+1)
	p.h.CopyText(ref)
	p.h.SetStatusMessage("Copied " + ref)
}

func placeOf(d plugin.Document) cc.Place {
	return cc.Place{Path: d.Path(), Pos: d.Buffer().Cursor()}
}

func (p *Plugin) track(d plugin.Document) {
	if d == nil || d != p.h.ActiveDocument() || d.Path() == "" {
		return
	}
	cur := placeOf(d)
	t := &p.nav.tracker
	if t.expect.Path != "" {
		if cur.Path == t.expect.Path {
			if cur.Pos.Line == t.expect.Pos.Line {
				t.expect = cc.Place{}
			}
			t.here = cur
			return
		}
		t.expect = cc.Place{}
	}
	here := t.here
	t.here = cur
	if here.Path == "" {
		return
	}
	if here.Path != cur.Path {
		p.history.Push(here)
		p.arriving(cur.Path)
		return
	}
	if lines := cur.Pos.Line - here.Pos.Line; lines >= bigJumpLines || -lines >= bigJumpLines {
		p.history.Push(here)
	}
}

func (p *Plugin) arriving(file string) {
	t := &p.nav.tracker
	t.expect = cc.Place{Path: file, Pos: buffer.Pos{Line: -1}}
	p.h.Post(func() {
		if t.expect.Path == file && t.expect.Pos.Line < 0 {
			t.expect = cc.Place{}
		}
	})
}

func (p *Plugin) stepResults(delta int) {
	if p.results.list.total == 0 {
		p.h.SetStatusMessage("No search results")
		return
	}
	p.results.step(delta)
}

func (p *Plugin) currentPlace() cc.Place {
	if d := p.h.ActiveDocument(); d != nil && d.Path() != "" {
		return placeOf(d)
	}
	return p.nav.tracker.here
}

func (p *Plugin) canGoBack() bool {
	return p.codeActive() || p.awayInView()
}

func (p *Plugin) awayInView() bool {
	d := p.h.ActiveDocument()
	if d == nil || d.Path() != "" || p.h.VirtualKey(d) == "" || p.nav.tracker.here.Path == "" {
		return false
	}
	lang := strings.ToLower(d.Markdown().Language())
	return lang == "diff" || lang == "patch" || lang == "udiff"
}

func (p *Plugin) goBack() {
	if p.awayInView() {
		p.travel(p.nav.tracker.here)
		return
	}
	to, ok := p.history.Back(p.currentPlace())
	if !ok {
		p.h.SetStatusMessage("No earlier location")
		return
	}
	p.travel(to)
}

func (p *Plugin) goForward() {
	to, ok := p.history.Forward(p.currentPlace())
	if !ok {
		p.h.SetStatusMessage("No later location")
		return
	}
	p.travel(to)
}

func (p *Plugin) travel(to cc.Place) {
	p.nav.tracker.here, p.nav.tracker.expect = to, to
	d, err := p.h.OpenDocumentAt(to.Path, to.Pos)
	if err != nil {
		p.h.SetStatusMessage("Cannot open " + p.rel(to.Path) + ": " + plugin.ErrorReason(err))
		return
	}
	p.h.FocusEditor()
	p.h.RevealPosition(d, d.Buffer().Clamp(to.Pos))
	p.settle(d)
}

func (p *Plugin) settle(d plugin.Document) {
	p.nav.tracker.here = placeOf(d)
	p.h.Post(func() {
		p.nav.tracker.expect = cc.Place{}
		if a := p.h.ActiveDocument(); a != nil && a.Path() != "" {
			p.nav.tracker.here = placeOf(a)
		}
	})
}

type landing int

const (
	landSelected landing = iota
	landOnName
)

func (p *Plugin) jump(file string, r buffer.Range, how landing) {
	from := p.currentPlace()
	if from.Path != "" {
		p.history.Push(from)
	}
	p.nav.tracker.here = cc.Place{Path: file, Pos: r.Start}
	p.nav.tracker.expect = p.nav.tracker.here
	d, err := p.h.OpenDocumentAt(file, r.Start)
	if err != nil {
		p.h.SetStatusMessage("Cannot open " + p.rel(file) + ": " + plugin.ErrorReason(err))
		return
	}
	p.h.FocusEditor()
	switch {
	case r.Empty():
		p.h.RevealPosition(d, r.Start)
	case how == landOnName:
		p.h.RevealRange(d, buffer.Range{Start: r.End, End: r.Start})
	default:
		p.h.RevealRange(d, r)
	}
	p.settle(d)
}

func (p *Plugin) ctrlClick(e plugin.ClickEvent) bool {
	if !e.Ctrl || e.Clicks != 1 || !isCode(e.Doc) {
		return false
	}
	line := e.Doc.Buffer().Line(e.Pos.Line)
	if _, _, ok := cc.IdentifierAt(line, e.Pos.Col); !ok {
		return false
	}
	p.definitionAt(e.Doc, e.Pos, false)
	return true
}

type symbolQuery struct {
	doc       plugin.Document
	path      string
	lang      string
	name      string
	qualifier string
	pos       buffer.Pos
	at        buffer.Range
	lines     []string
	version   uint64
}

func (p *Plugin) queryAt(d plugin.Document, pos buffer.Pos) (symbolQuery, bool) {
	b := d.Buffer()
	line := b.Line(pos.Line)
	start, end, ok := cc.IdentifierAt(line, pos.Col)
	if !ok {
		return symbolQuery{}, false
	}
	return symbolQuery{
		doc: d, path: d.Path(), lang: d.Markdown().Language(), name: line[start:end],
		qualifier: cc.QualifierBefore(line, start), pos: pos,
		at:    buffer.Range{Start: buffer.Pos{Line: pos.Line, Col: start}, End: buffer.Pos{Line: pos.Line, Col: end}},
		lines: snapshot(d), version: b.Version(),
	}, true
}

func (p *Plugin) definitionAtCursor(peek bool) {
	d := p.activeCode()
	if d == nil {
		return
	}
	p.definitionAt(d, d.Buffer().Cursor(), peek)
}

func (p *Plugin) definitionAt(d plugin.Document, pos buffer.Pos, peek bool) {
	q, ok := p.queryAt(d, pos)
	if !ok {
		p.h.SetStatusMessage("No symbol under the cursor")
		return
	}
	p.nav.defSeq++
	seq := p.nav.defSeq
	done := p.h.Busy("Finding the definition of " + q.name)
	finish := func(found []cc.Candidate, how string) {
		done()
		if seq != p.nav.defSeq || p.h.ActiveDocument() != d || d.Buffer().Version() != q.version {
			return
		}
		p.presentDefinitions(q, found, how, peek)
	}
	p.lsp.definition(q, func(locs []cc.Location, served bool) {
		if served && len(locs) > 0 {
			finish(p.candidatesFrom(locs), "language server")
			return
		}
		p.heuristicDefinitions(q, func(found []cc.Candidate) { finish(found, "text search") })
	})
}

func (p *Plugin) candidatesFrom(locs []cc.Location) []cc.Candidate {
	buffers := p.openBuffers()
	out := make([]cc.Candidate, 0, len(locs))
	for _, l := range locs {
		c := cc.Candidate{Path: l.Path, Pos: l.Range.Start, Score: 1}
		c.Text = p.lineOf(buffers, l.Path, l.Range.Start.Line)
		out = append(out, c)
	}
	return out
}

func (p *Plugin) lineOf(buffers map[string][]string, file string, line int) string {
	if lines, ok := buffers[file]; ok {
		if line < len(lines) {
			return lines[line]
		}
		return ""
	}
	for _, d := range p.h.Documents() {
		if d.Path() == file {
			if line < d.Buffer().LineCount() {
				return d.Buffer().Line(line)
			}
			return ""
		}
	}
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		return ""
	}
	lines := cc.SplitLines(string(data))
	if line < len(lines) {
		return lines[line]
	}
	return ""
}

func (p *Plugin) presentDefinitions(q symbolQuery, found []cc.Candidate, how string, peek bool) {
	all := found
	found = withoutSelf(q, found)
	switch {
	case len(found) == 0 && len(all) > 0:
		p.h.SetStatusMessage("This is the definition of " + q.name + "; listing its references")
		p.showReferences(q)
	case len(found) == 0:
		p.h.SetStatusMessage("No definition found for " + q.name)
	case len(found) == 1 || decisive(found):
		p.goToCandidate(q, found[0], peek)
	default:
		p.pickCandidate(q, found, how, peek)
	}
}

func withoutSelf(q symbolQuery, found []cc.Candidate) []cc.Candidate {
	out := found[:0:0]
	for _, c := range found {
		if c.Path == q.path && c.Pos.Line == q.at.Start.Line && c.Pos.Col >= q.at.Start.Col && c.Pos.Col <= q.at.End.Col {
			continue
		}
		out = append(out, c)
	}
	return out
}

const decisiveMargin = 15

func decisive(found []cc.Candidate) bool {
	return len(found) > 1 && found[0].Score-found[1].Score >= decisiveMargin
}

func (p *Plugin) goToCandidate(q symbolQuery, c cc.Candidate, peek bool) {
	end := c.Pos
	if line := c.Text; c.Pos.Col <= len(line) && strings.HasPrefix(line[c.Pos.Col:], q.name) {
		end.Col += len(q.name)
	}
	r := buffer.Range{Start: c.Pos, End: end}
	if peek {
		p.peek(q, c)
		return
	}
	p.jump(c.Path, r, landOnName)
}

func (p *Plugin) pickCandidate(q symbolQuery, found []cc.Candidate, how string, peek bool) {
	if len(found) > maxPicked {
		found = found[:maxPicked]
	}
	items := make([]plugin.PickItem, len(found))
	ic := p.h.Icons()
	for i, c := range found {
		items[i] = plugin.PickItem{
			Label: p.rel(c.Path) + ":" + itoa(c.Pos.Line+1), Detail: strings.TrimSpace(c.Text),
			Icon: ic.ForFile(c.Path), HasIcon: true, Data: c, FilterText: p.rel(c.Path) + " " + strings.TrimSpace(c.Text),
		}
	}
	title := "Definitions of " + q.name
	if how != "language server" {
		title += " (text search)"
	}
	p.h.Pick(plugin.PickOptions{
		Title: title, Placeholder: plural(len(found), "candidate") + " · type to filter", Items: items,
		Preview: func(item plugin.PickItem) []string { return p.previewAround(item.Data.(cc.Candidate)) },
		OnAccept: func(item plugin.PickItem) {
			p.goToCandidate(q, item.Data.(cc.Candidate), peek)
		},
	})
}

const (
	maxPicked     = 60
	previewBefore = 3
	previewAfter  = 30
)

func (p *Plugin) previewAround(c cc.Candidate) []string {
	lines := p.fileLines(c.Path)
	if len(lines) == 0 {
		return []string{"(empty or unreadable)"}
	}
	from := max(0, c.Pos.Line-previewBefore)
	to := min(len(lines), c.Pos.Line+previewAfter)
	out := make([]string, 0, to-from)
	for i := from; i < to; i++ {
		out = append(out, strings.ReplaceAll(lines[i], "\t", "    "))
	}
	return out
}

func (p *Plugin) fileLines(file string) []string {
	for _, d := range p.h.Documents() {
		if d.Path() == file {
			return snapshot(d)
		}
	}
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		return nil
	}
	return cc.SplitLines(string(data))
}

func family(file string) string {
	switch ext := strings.ToLower(path.Ext(file)); ext {
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".vue", ".svelte":
		return "js"
	case ".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".hxx", ".ipp", ".inl", ".m", ".mm":
		return "c"
	case ".py", ".pyi", ".pyx":
		return "py"
	case ".sh", ".bash", ".zsh", ".ksh":
		return "sh"
	case ".yml", ".yaml":
		return "yaml"
	case ".kt", ".kts":
		return "kt"
	default:
		if ext == "" {
			return path.Base(file)
		}
		return ext
	}
}
