package mdedit

import (
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

const ID = "mdedit"

const keyPriority = 50

type Plugin struct {
	h         plugin.Host
	pairs     pairState
	tables    tableWatch
	continued *continuation
	filling   *fillIn
}

func New() *Plugin { return &Plugin{} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Markdown Editing", Description: "Smart lists, tables, formatting toggles, auto-pairing and the Format and Insert menus"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.declareOptions()
	p.registerFormatCommands()
	p.registerBlockCommands()
	p.registerTableCommands()
	p.registerInsertCommands()
	p.registerCitations()
	p.registerPairs()
	h.AddTextInputObserver(p.swallowDuplicateMarker)
	p.registerMenus()
	p.registerTasks()
	h.AddKeyInterceptor(keyPriority, p.interceptKey)
	h.AddCursorListener(p.cursorMoved)
	h.AddDocumentListener(p.documentEvent)
	h.AddPasteInterceptor(p.pasteLink)
}

func prose(d plugin.Document) bool { return d != nil && d.Markdown().IsMarkdown() }

func (p *Plugin) interceptKey(d plugin.Document, e plugin.KeyEvent) bool {
	if !prose(d) {
		return p.codeKey(d, e)
	}
	switch e.Key {
	case "enter":
		return p.finishFillIn(d) || p.enter(d)
	case "tab":
		return p.tab(d, 1)
	case "shift+tab":
		return p.tab(d, -1)
	case "backspace":
		return p.backspacePair(d)
	}
	if e.Text == "|" && p.tablePipe(d) {
		return true
	}
	if e.Text != "" {
		return p.typed(d, e.Text)
	}
	return p.lineCommandKey(d, e.Key)
}

func (p *Plugin) documentEvent(e plugin.DocumentEvent) {
	switch e.Kind {
	case plugin.DocumentChanged:
		p.tableChanged(e.Doc, e.Change)
	case plugin.DocumentClosed:
		p.tables.forget(e.Doc)
		p.pairs.forget(e.Doc)
	}
}

func (p *Plugin) cursorMoved(d plugin.Document) {
	if c := p.continued; c != nil && c.docID == d.ID() {
		if _, _, alive := c.typedMarker(d.Buffer()); !alive {
			p.continued = nil
		}
	}
	p.fillInMoved(d)
	p.pairs.cursorMoved(d)
	p.tableCursorMoved(d)
}

func (p *Plugin) document() plugin.Document {
	d := p.h.ActiveDocument()
	if !prose(d) || p.h.ActiveViewID(d) != "" {
		return nil
	}
	return d
}

func (p *Plugin) codeKey(d plugin.Document, e plugin.KeyEvent) bool {
	switch {
	case e.Key == "enter":
		return p.bracketEnter(d) || p.blockEnter(d)
	case e.Key == "backspace":
		return p.backspacePair(d)
	case e.Text != "" && (!d.Buffer().HasSelection() || codeWrapPairs[e.Text] != ""):
		return p.typed(d, e.Text)
	}
	return false
}

func (p *Plugin) command(id, title, category string, run func(d plugin.Document), keys ...string) {
	p.commandWhen(id, title, category, nil, run, keys...)
}

func (p *Plugin) commandWhen(id, title, category string, when func(d plugin.Document) bool, run func(d plugin.Document), keys ...string) {
	p.h.AddCommand(plugin.Command{
		ID: id, Title: title, Category: category, Keys: keys, Keywords: commandKeywords[id], Scope: plugin.ScopeEditor,
		Enabled: func() bool {
			d := p.document()
			return d != nil && (when == nil || when(d))
		},
		Run: func() {
			if d := p.document(); d != nil {
				run(d)
			}
		},
	})
}

func (p *Plugin) report(action string, err error) {
	if err != nil {
		p.h.Toast(plugin.ToastError, action+": "+err.Error())
	}
}

func (p *Plugin) reveal(d plugin.Document) {
	b := d.Buffer()
	sel := b.Selection()
	p.h.EditorAction("clear-selection")
	b.SetSelection(sel)
}

func (p *Plugin) apply(d plugin.Document, edits []buffer.Edit, sel buffer.Selection) bool {
	if err := d.Apply(edits); err != nil {
		p.report("Edit", err)
		return false
	}
	d.Buffer().SetSelection(sel)
	p.reveal(d)
	return true
}

func (p *Plugin) commit(d plugin.Document, dr *draft, sel buffer.Selection) bool {
	if !p.commitQuietly(d, dr, sel) {
		return false
	}
	p.reveal(d)
	return true
}

func (p *Plugin) commitQuietly(d plugin.Document, dr *draft, sel buffer.Selection) bool {
	b := d.Buffer()
	if edits := dr.edits(b.Cursor(), sel.Head); len(edits) > 0 {
		if err := d.Apply(edits); err != nil {
			p.report("Edit", err)
			return false
		}
	}
	b.SetSelection(sel)
	return true
}

func caret(pos buffer.Pos) buffer.Selection { return buffer.Selection{Anchor: pos, Head: pos} }

type bufferLines struct{ b *buffer.Buffer }

func (s bufferLines) Len() int          { return s.b.LineCount() }
func (s bufferLines) Line(i int) string { return s.b.Line(i) }
func (s bufferLines) TabWidth() int     { return s.b.Options().TabWidth }

func structural(d plugin.Document, line int) bool {
	switch d.Markdown().Info(line).Block {
	case markdown.BlockCode, markdown.BlockFence, markdown.BlockFrontMatter, markdown.BlockMath, markdown.BlockHTML:
		return true
	}
	return false
}

func selectedLines(b *buffer.Buffer) (first, last int) {
	r := b.Selection().Range()
	first, last = r.Start.Line, r.End.Line
	if last > first && r.End.Col == 0 {
		last--
	}
	return first, last
}
