package slide

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/markup"
	"mdoffice/internal/core/pixels"
	"mdoffice/internal/core/safeurl"
	"mdoffice/internal/core/texmath"
	"mdoffice/internal/core/theme"
)

type htmlWriter struct {
	b      strings.Builder
	th     *theme.Theme
	banner string
	cards  []theme.Color
}

func esc(s string) string { return markup.Escape(s) }

func safeURL(u string) string { return safeurl.Link(u) }

func (w *htmlWriter) inline(runs []Run) string {
	var b strings.Builder
	for _, r := range runs {
		if r.Break {
			b.WriteString("<br>")
			continue
		}
		b.WriteString(inlineHTML(r))
	}
	return b.String()
}

func inlineHTML(r Run) string {
	text := esc(r.Text)
	switch r.Kind {
	case markdown.KindImageAlt:
		src, ok := safeurl.Image(r.URL)
		if !ok {
			return `<span class="missing-picture">` + text + "</span>"
		}
		return fmt.Sprintf(`<img src="%s" alt="%s">`, esc(src), text)
	case markdown.KindFootnote:
		return "<sup>" + text + "</sup>"
	case markdown.KindCode:
		return "<code>" + text + "</code>"
	case markdown.KindMath:
		return texmath.MathML(r.Text, false)
	case markdown.KindTag:
		return `<span class="tag">` + text + "</span>"
	case markdown.KindWikiTarget, markdown.KindWikiAlias, markdown.KindWikiHeading:
		return `<span class="wiki">` + text + "</span>"
	case markdown.KindAutolink:
		target := strings.Trim(r.Text, "<>")
		return fmt.Sprintf(`<a href="%s">%s</a>`, esc(safeURL(target)), esc(target))
	}
	if r.Flags.Has(markdown.FlagBold) {
		text = "<strong>" + text + "</strong>"
	}
	if r.Flags.Has(markdown.FlagItalic) {
		text = "<em>" + text + "</em>"
	}
	if r.Flags.Has(markdown.FlagStrike) || r.Flags.Has(markdown.FlagDone) {
		text = "<del>" + text + "</del>"
	}
	if r.Flags.Has(markdown.FlagHighlight) {
		text = "<mark>" + text + "</mark>"
	}
	if r.Flags.Has(markdown.FlagLink) && r.URL != "" {
		text = fmt.Sprintf(`<a href="%s">%s</a>`, esc(safeURL(r.URL)), text)
	}
	return text
}

func stepAttr(step int) string {
	if step <= 0 {
		return ""
	}
	return fmt.Sprintf(` data-step="%d"`, step)
}

func alignClass(a Align) string {
	switch a {
	case AlignCenter:
		return " center"
	case AlignRight:
		return " right"
	}
	return ""
}

func (w *htmlWriter) printf(format string, args ...any) {
	fmt.Fprintf(&w.b, format, args...)
}

func (w *htmlWriter) block(b Block) {
	attr := stepAttr(b.Step)
	class := strings.TrimSpace(alignClass(b.Align))
	switch b.Kind {
	case BlockHeading:
		w.heading(b, class, attr)
	case BlockParagraph:
		w.printf("<p class=\"%s\"%s>%s</p>\n", class, attr, w.inline(b.Text))
	case BlockList:
		w.list(b)
	case BlockQuote:
		w.quote(b, attr)
	case BlockCode:
		w.code(b, attr)
	case BlockTable:
		w.table(b, attr, class)
	case BlockImage:
		if len(b.Row) > 0 {
			w.printf("<div class=\"pictures %s\"%s>\n", class, attr)
			for _, item := range b.Row {
				w.printf("<figure>%s<figcaption>%s</figcaption></figure>\n", w.inline(item.Text), esc(plainRuns(item.Text)))
			}
			w.b.WriteString("</div>\n")
			break
		}
		size := ""
		if b.Scale > 0 {
			size = fmt.Sprintf(" style=\"--w:%d%%\"", b.Scale)
		}
		w.printf("<figure class=\"%s\"%s%s>%s<figcaption>%s</figcaption></figure>\n", class, attr, size, w.inline(b.Text), esc(plainRuns(b.Text)))
	case BlockPixels:
		w.art(b, attr, class)
	case BlockRule:
		w.printf("<hr%s>\n", attr)
	case BlockMath:
		source := make([]string, len(b.Code))
		for i, line := range b.Code {
			source[i] = plainRuns(line)
		}
		w.printf("<div class=\"math center\"%s>%s</div>\n", attr, texmath.MathML(strings.Join(source, "\n"), true))
	}
}

func listStart(item Item) string {
	if !item.Ordered {
		return ""
	}
	digits := strings.TrimRight(item.Marker, ".)")
	if n, err := strconv.Atoi(digits); err == nil && n != 1 {
		return fmt.Sprintf(" start=\"%d\"", n)
	}
	return ""
}

func (w *htmlWriter) list(b Block) {
	depth := -1
	var open []string
	closeTo := func(target int) {
		for depth > target {
			w.printf("</li></%s>\n", open[len(open)-1])
			open = open[:len(open)-1]
			depth--
		}
	}
	openList := func(tag string, item Item) {
		w.printf("<%s class=\"%s\"%s>\n", tag, strings.TrimSpace(alignClass(b.Align)), listStart(item))
		open = append(open, tag)
		depth++
	}
	for _, item := range b.Items {
		tag := "ul"
		if item.Ordered {
			tag = "ol"
		}
		switch {
		case item.Depth > depth:
			for depth < item.Depth {
				openList(tag, item)
			}
		default:
			closeTo(item.Depth)
			if open[len(open)-1] != tag {
				closeTo(item.Depth - 1)
				openList(tag, item)
			} else {
				w.b.WriteString("</li>\n")
			}
		}
		class, mark := "", ""
		switch item.Task {
		case TaskOpen:
			class, mark = "task", `<span class="box">&#9744;</span> `
		case TaskDone:
			class, mark = "task done", `<span class="box">&#10003;</span> `
		}
		w.printf("<li class=\"%s\"%s>%s%s", class, stepAttr(item.Step), mark, w.inline(item.Text))
	}
	closeTo(-1)
}

func (w *htmlWriter) table(b Block, attr, class string) {
	w.printf("<table class=\"%s\"%s>\n", class, attr)
	for r, row := range b.Table.Rows {
		tag := "td"
		if r == 0 {
			tag = "th"
		}
		w.b.WriteString("<tr>")
		for col, cell := range row {
			align := [...]string{AlignLeft: "left", AlignCenter: "center", AlignRight: "right"}[cellAlign(b.Table, col, r > 0 && numeric(plainRuns(cell.Text)))]
			w.printf("<%s style=\"text-align:%s\">%s</%s>", tag, align, w.inline(cell.Text), tag)
		}
		w.b.WriteString("</tr>\n")
	}
	w.b.WriteString("</table>\n")
}

func (w *htmlWriter) art(b Block, attr, class string) {
	scale := max(1, min(16, 512/max(b.Art.Width(), b.Art.Height(), 1)))
	data, err := pixels.EncodePNG(b.Art, scale)
	if err != nil {
		w.printf("<pre%s><code>%s</code></pre>\n", attr, esc(strings.Join(b.ArtLines, "\n")))
		return
	}
	w.printf("<figure class=\"art %s\"%s><img alt=\"Pixel art\" width=\"%d\" height=\"%d\" src=\"data:image/png;base64,%s\"></figure>\n",
		class, attr, b.Art.Width()*scale, b.Art.Height()*scale, base64.StdEncoding.EncodeToString(data))
}

func nonEmpty(values ...string) []string {
	var out []string
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (w *htmlWriter) blocks(blocks []Block) {
	for _, b := range blocks {
		w.block(b)
	}
}
