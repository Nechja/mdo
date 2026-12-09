package code

import (
	"mdoffice/internal/core/buffer"
	cc "mdoffice/internal/core/code"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

const maxBraceLineBytes = 4000

type braces struct {
	docID   int
	version uint64
	cursor  buffer.Pos
	pair    [2]buffer.Pos
	ok      bool
}

func (p *Plugin) registerBraces() {
	p.brace = &braces{}
	p.h.AddCursorListener(func(d plugin.Document) { p.updateBraces(d) })
	p.h.AddDecorator(p.decorateBraces)
	p.h.AddCommand(plugin.Command{
		ID: "code.jump-to-bracket", Title: "Go to Matching Bracket", Category: "Go", Keys: []string{"ctrl+shift+\\", "alt+]"},
		Scope: plugin.ScopeEditor, Enabled: p.codeActive, Run: p.jumpToBracket,
	})
	p.h.AddMenuItems(plugin.MenuGo, 13, plugin.CommandItem("code.jump-to-bracket"))
}

func (p *Plugin) updateBraces(d plugin.Document) {
	b := p.brace
	if !isCode(d) {
		b.ok = false
		return
	}
	cur := d.Buffer().Cursor()
	if b.docID == d.ID() && b.version == d.Buffer().Version() && b.cursor == cur {
		return
	}
	b.docID, b.version, b.cursor = d.ID(), d.Buffer().Version(), cur
	b.pair, b.ok = matchAt(d, cur)
}

func matchAt(d plugin.Document, cur buffer.Pos) ([2]buffer.Pos, bool) {
	buf := d.Buffer()
	line := buf.Line(cur.Line)
	if len(line) > maxBraceLineBytes {
		return [2]buffer.Pos{}, false
	}
	col, ok := cc.BracketAt(line, cur.Col)
	if !ok {
		return [2]buffer.Pos{}, false
	}
	at := buffer.Pos{Line: cur.Line, Col: col}
	lines := windowLines(buf, cur.Line)
	other, ok := cc.MatchBracket(lines.lines, buffer.Pos{Line: cur.Line - lines.first, Col: col})
	if !ok {
		return [2]buffer.Pos{}, false
	}
	other.Line += lines.first
	return [2]buffer.Pos{at, other}, true
}

type window struct {
	first int
	lines []string
}

const braceWindow = 3000

func windowLines(b *buffer.Buffer, around int) window {
	first := max(0, around-braceWindow)
	last := min(b.LineCount(), around+braceWindow)
	w := window{first: first, lines: make([]string, last-first)}
	for i := range w.lines {
		w.lines[i] = b.Line(first + i)
	}
	return w
}

func (p *Plugin) decorateBraces(d plugin.Document, line int) plugin.LineDecorations {
	b := p.brace
	if !b.ok || b.docID != d.ID() || b.version != d.Buffer().Version() {
		return plugin.LineDecorations{}
	}
	var out plugin.LineDecorations
	for _, at := range b.pair {
		if at.Line == line {
			out.Spans = append(out.Spans, plugin.SpanDecoration{Start: at.Col, End: at.Col + 1, Role: theme.MatchingBracket, Priority: plugin.LayerMarkup, KeepForeground: true})
		}
	}
	return out
}

func (p *Plugin) jumpToBracket() {
	d := p.activeCode()
	if d == nil {
		return
	}
	cur := d.Buffer().Cursor()
	pair, ok := matchAt(d, cur)
	if !ok {
		p.h.SetStatusMessage("No bracket at the cursor")
		return
	}
	target := pair[1]
	d.Buffer().MoveTo(target, false)
	p.h.RevealPosition(d, target)
}
