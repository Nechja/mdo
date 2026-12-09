package mdedit

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

var openingBrackets = map[byte]byte{'{': '}', '(': ')', '[': ']'}

func indentUnit(o buffer.Options) string {
	if o.UseTabs {
		return "\t"
	}
	return strings.Repeat(" ", o.IndentWidth)
}

func bracketBreak(line string, col int, unit string) (from, to int, text string, caretCol int, ok bool) {
	before := strings.TrimRight(line[:col], " \t")
	if before == "" {
		return 0, 0, "", 0, false
	}
	closer, isOpen := openingBrackets[before[len(before)-1]]
	if !isOpen {
		return 0, 0, "", 0, false
	}
	after := strings.TrimLeft(line[col:], " \t")
	indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	inner := indent + unit
	switch {
	case after == "":
		text = "\n" + inner
	case after[0] == closer:
		text = "\n" + inner + "\n" + indent
	default:
		return 0, 0, "", 0, false
	}
	return len(before), len(line) - len(after), text, len(inner), true
}

func (p *Plugin) bracketEnter(d plugin.Document) bool {
	b := d.Buffer()
	if b.HasSelection() {
		return false
	}
	cur := b.Cursor()
	from, to, text, col, ok := bracketBreak(b.Line(cur.Line), cur.Col, indentUnit(b.Options()))
	if !ok {
		return false
	}
	return p.apply(d, []buffer.Edit{{
		Range: buffer.Range{Start: buffer.Pos{Line: cur.Line, Col: from}, End: buffer.Pos{Line: cur.Line, Col: to}},
		Text:  text,
	}}, caret(buffer.Pos{Line: cur.Line + 1, Col: col}))
}
