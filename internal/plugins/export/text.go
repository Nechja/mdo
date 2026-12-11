package export

import (
	"fmt"
	"strconv"
	"strings"

	"mdoffice/internal/core/sheet"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	minWrapWidth  = 20
	codeIndent    = "    "
	maxRuleLength = 72
)

type textWriter struct {
	width int
	lines []string
}

func RenderText(doc *document, width int) string {
	w := &textWriter{width: max(minWrapWidth, width)}
	if doc.titlePage {
		w.emit("", "", doc.title)
		if byline := doc.byline(); byline != "" {
			w.emit("", "", byline)
		}
		w.gap()
		w.lines = append(w.lines, pageBreak)
		w.gap()
	}
	for _, line := range []string{doc.subtitle, doc.byline()} {
		if line != "" && !doc.titlePage {
			w.emit("", "", line)
		}
	}
	w.blocks(doc.blocks, "", "")
	if len(doc.footnotes) > 0 {
		w.gap()
		w.lines = append(w.lines, strings.Repeat("-", min(w.width, 12)))
		for _, note := range doc.footnotes {
			label := "[" + strconv.Itoa(note.number) + "] "
			w.blocks(note.blocks, label, strings.Repeat(" ", len(label)))
		}
	}
	for len(w.lines) > 0 && w.lines[len(w.lines)-1] == "" {
		w.lines = w.lines[:len(w.lines)-1]
	}
	if len(w.lines) == 0 {
		return ""
	}
	return strings.Join(w.lines, "\n") + "\n"
}

func (w *textWriter) gap() {
	if n := len(w.lines); n > 0 && strings.TrimSpace(w.lines[n-1]) != "" {
		w.lines = append(w.lines, "")
	}
}

func (w *textWriter) emit(first, rest, text string) {
	for i, line := range w.wrap(text, w.width-draw.TextWidth(first)) {
		prefix := rest
		if i == 0 {
			prefix = first
		}
		w.lines = append(w.lines, strings.TrimRight(prefix+line, " "))
	}
}

func (w *textWriter) wrap(text string, width int) []string {
	var out []string
	for _, paragraph := range strings.Split(text, "\n") {
		out = append(out, widget.WrapText(strings.Join(strings.Fields(paragraph), " "), max(8, width))...)
	}
	return out
}

func (w *textWriter) blocks(blocks []node, first, rest string) {
	for i, b := range blocks {
		if i > 0 {
			first = rest
		}
		w.block(b, first, rest)
	}
}

func (w *textWriter) separated(first, rest string, body func()) {
	if strings.TrimSpace(first) == "" || first == rest {
		w.gapWith(rest)
	}
	body()
}

func (w *textWriter) gapWith(prefix string) {
	n := len(w.lines)
	if n == 0 || strings.TrimSpace(strings.TrimPrefix(w.lines[n-1], strings.TrimRight(prefix, " "))) == "" {
		return
	}
	if strings.Contains(prefix, ">") && strings.Trim(w.lines[n-1], "> ") == "" {
		return
	}
	w.lines = append(w.lines, strings.TrimRight(prefix, " "))
}

func (w *textWriter) block(n node, first, rest string) {
	switch n.kind {
	case nodeParagraph:
		w.separated(first, rest, func() { w.emit(first, rest, textOf(n.text)) })
	case nodeFigure:
		caption := textOf(n.caption)
		if n.callout != "" && caption != "" {
			caption = n.callout + ": " + caption
		} else if n.callout != "" {
			caption = n.callout
		}
		w.separated(first, rest, func() { w.emit(first, rest, caption) })
	case nodeHeading:
		if strings.TrimSpace(textOf(n.text)+first) != "" {
			w.separated(first, rest, func() { w.heading(n, first, rest) })
		}
	case nodePageBreak:
		w.separated(first, rest, func() { w.lines = append(w.lines, pageBreak) })
	case nodeRule:
		w.separated(first, rest, func() {
			w.lines = append(w.lines, first+strings.Repeat("-", max(3, min(maxRuleLength, w.width-draw.TextWidth(first)))))
		})
	case nodeCode:
		w.separated(first, rest, func() {
			for i, line := range n.code {
				prefix := rest
				if i == 0 {
					prefix = first
				}
				w.lines = append(w.lines, strings.TrimRight(prefix+codeIndent+strings.ReplaceAll(line, "\t", codeIndent), " "))
			}
		})
	case nodePixels:
		w.separated(first, rest, func() { w.emit(first, rest, fmt.Sprintf("[Pixel art, %d×%d]", n.width, n.height)) })
	case nodeDiagram:
		w.separated(first, rest, func() {
			for i, line := range n.code {
				prefix := rest
				if i == 0 {
					prefix = first
				}
				w.lines = append(w.lines, strings.TrimRight(prefix+codeIndent+line, " "))
			}
		})
	case nodeQuote:
		w.separated(first, rest, func() { w.blocks(n.children, first+"> ", rest+"> ") })
	case nodeCallout:
		w.separated(first, rest, func() {
			w.emit(first+"> ", rest+"> ", strings.ToUpper(n.callout)+": "+textOf(n.text))
			w.blocks(n.children, rest+"> ", rest+"> ")
		})
	case nodeList:
		w.separated(first, rest, func() { w.list(n, first, rest) })
	case nodeTable:
		w.separated(first, rest, func() { w.table(n.table, first, rest) })
	case nodeMath:
		w.separated(first, rest, func() { w.mathBlock(n, first, rest) })
	}
}

func headingUnderline(level int) string {
	switch level {
	case 1:
		return "="
	case 2:
		return "-"
	}
	return "."
}

func (w *textWriter) heading(n node, first, rest string) {
	text := textOf(n.text)
	if strings.TrimSpace(text) == "" {
		w.lines = append(w.lines, strings.TrimRight(first, " "))
		return
	}
	widest := 0
	for _, line := range w.wrap(text, w.width-draw.TextWidth(first)) {
		widest = max(widest, draw.TextWidth(line))
	}
	w.emit(first, rest, text)
	if widest > 0 {
		w.lines = append(w.lines, rest+strings.Repeat(headingUnderline(n.level), widest))
	}
}

func (w *textWriter) list(n node, first, rest string) {
	for i, item := range n.items {
		marker := "- "
		if n.ordered {
			marker = strconv.Itoa(n.start+i) + ". "
		}
		switch {
		case item.task && item.done:
			marker += "[x] "
		case item.task:
			marker += "[ ] "
		}
		lead := rest
		if i == 0 {
			lead = first
		}
		hang := rest + strings.Repeat(" ", len(marker))
		childHang := hang
		if item.task {
			childHang = rest + strings.Repeat(" ", len(marker)-len("[ ] "))
		}
		if len(item.blocks) == 0 {
			w.lines = append(w.lines, strings.TrimRight(lead+marker, " "))
			continue
		}
		before := len(w.lines)
		w.itemBlocks(item.blocks, lead+marker, hang, childHang, n.loose)
		if n.loose && i < len(n.items)-1 && len(w.lines) > before {
			w.lines = append(w.lines, strings.TrimRight(rest, " "))
		}
	}
}

func (w *textWriter) itemBlocks(blocks []node, first, textHang, rest string, loose bool) {
	for i, b := range blocks {
		if i == 0 && b.kind == nodeParagraph {
			w.emit(first, textHang, textOf(b.text))
			continue
		}
		if i == 0 && b.kind == nodeList {
			w.lines = append(w.lines, strings.TrimRight(first, " "))
		}
		if b.kind == nodeList && !loose {
			w.list(b, rest, rest)
			continue
		}
		lead := rest
		if i == 0 && b.kind != nodeList {
			lead = first
		}
		w.block(b, lead, rest)
	}
}

func pad(text string, width int, align sheet.Alignment) string {
	space := max(0, width-draw.TextWidth(text))
	switch align {
	case sheet.AlignRight:
		return strings.Repeat(" ", space) + text
	case sheet.AlignCenter:
		return strings.Repeat(" ", space/2) + text + strings.Repeat(" ", space-space/2)
	}
	return text + strings.Repeat(" ", space)
}

func (w *textWriter) table(t *tableNode, first, rest string) {
	rows := append([][]tableCell{t.head}, t.rows...)
	widths := make([]int, len(t.head))
	texts := make([][]string, len(rows))
	for r, row := range rows {
		texts[r] = make([]string, len(widths))
		for c := range widths {
			if c < len(row) {
				texts[r][c] = textOf(row[c].text)
			}
			widths[c] = max(widths[c], draw.TextWidth(texts[r][c]))
		}
	}
	line := func(prefix string, cells []string) {
		parts := make([]string, len(cells))
		for c, cell := range cells {
			parts[c] = pad(cell, widths[c], t.align[c])
		}
		w.lines = append(w.lines, strings.TrimRight(prefix+strings.Join(parts, "  "), " "))
	}
	line(first, texts[0])
	dashes := make([]string, len(widths))
	for c, width := range widths {
		dashes[c] = strings.Repeat("-", max(1, width))
	}
	w.lines = append(w.lines, rest+strings.Join(dashes, "  "))
	for _, row := range texts[1:] {
		line(rest, row)
	}
}

func textOf(spans []span) string {
	var b strings.Builder
	writeText(&b, spans)
	return b.String()
}

func writeText(b *strings.Builder, spans []span) {
	for _, s := range spans {
		switch s.kind {
		case spanBreak:
			if s.text == "" {
				b.WriteByte('\n')
			} else {
				b.WriteByte(' ')
			}
		case spanEntity:
			b.WriteString(unescapeEntity(s.text))
		case spanMath:
			b.WriteString(mathSource(s))
		case spanFootnote:
			b.WriteString("[" + strconv.Itoa(s.number) + "]")
		case spanImage:
			if s.text != "" {
				b.WriteString("[" + s.text + "]")
			}
		case spanLink:
			label := textOf(s.children)
			b.WriteString(label)
			if !s.broken && s.href != "" && s.href != label && "mailto:"+label != s.href && !strings.HasPrefix(s.href, "#") {
				b.WriteString(" (" + s.href + ")")
			}
		default:
			b.WriteString(s.text)
			writeText(b, s.children)
		}
	}
}
