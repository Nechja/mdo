package export

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"mdoffice/internal/core/markup"
	"mdoffice/internal/core/safeurl"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/core/texmath"
)

type htmlWriter struct {
	b        strings.Builder
	noteRefs map[int]bool
}

func esc(s string) string { return markup.Escape(s) }

func urlScheme(href string) string { return safeurl.Scheme(href) }

func safeHref(href string) string { return safeurl.Link(href) }

func RenderHTML(doc *document, look Look) string {
	w := &htmlWriter{noteRefs: map[int]bool{}}
	fmt.Fprintf(&w.b, "<!DOCTYPE html>\n<html lang=\"%s\">\n<head>\n<meta charset=\"utf-8\">\n", esc(doc.language()))
	w.b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	w.b.WriteString("<meta name=\"generator\" content=\"MDO\">\n")
	fmt.Fprintf(&w.b, "<meta name=\"mdo-theme\" content=\"%s\">\n", esc(look.id()))
	if doc.author != "" {
		fmt.Fprintf(&w.b, "<meta name=\"author\" content=\"%s\">\n", esc(doc.author))
	}
	css := look.CSS()
	if look.PageNumbers && doc.titlePage {
		css += coverUnnumbered
	}
	fmt.Fprintf(&w.b, "<title>%s</title>\n<style>\n%s</style>\n</head>\n<body>\n", esc(doc.title), css)
	if stripes := look.stripes(); len(stripes) > 0 {
		w.b.WriteString("<div class=\"stripes\" aria-hidden=\"true\">")
		for _, s := range stripes {
			fmt.Fprintf(&w.b, "<span style=\"%s\"></span>", s.style())
		}
		w.b.WriteString("</div>\n")
	}
	w.b.WriteString("<main>\n")
	w.body(doc)
	w.b.WriteString("</main>\n</body>\n</html>\n")
	return w.b.String()
}

func RenderFragment(doc *document) string {
	w := &htmlWriter{noteRefs: map[int]bool{}}
	w.body(doc)
	return w.b.String()
}

func (w *htmlWriter) body(doc *document) {
	if doc.titlePage {
		fmt.Fprintf(&w.b, "<section class=\"title-page\">\n<p class=\"cover-title\">%s</p>\n", esc(doc.title))
		if byline := doc.byline(); byline != "" {
			fmt.Fprintf(&w.b, "<p class=\"cover-meta\">%s</p>\n", esc(byline))
		}
		w.b.WriteString("</section>\n<div class=\"page-break\"></div>\n")
	}
	if doc.subtitle != "" {
		fmt.Fprintf(&w.b, "<p class=\"doc-title\">%s</p>\n", esc(doc.subtitle))
	}
	if byline := doc.byline(); byline != "" && !doc.titlePage {
		fmt.Fprintf(&w.b, "<p class=\"doc-meta\">%s</p>\n", esc(byline))
	}
	w.contents(doc)
	if doc.chapterNotes {
		w.chapters(doc)
		return
	}
	w.blocks(doc.blocks)
	w.footnotes(doc.footnotes)
}

var footnoteRef = regexp.MustCompile(`<sup class="fn"><a[^>]* href="#fn-(\d+)"`)

func (w *htmlWriter) chapters(doc *document) {
	byNumber := map[int]footnote{}
	for _, note := range doc.footnotes {
		byNumber[note.number] = note
	}
	listed := map[int]bool{}
	chapter := func(blocks []node) {
		sub := &htmlWriter{noteRefs: w.noteRefs}
		sub.blocks(blocks)
		html := sub.b.String()
		w.b.WriteString(html)
		var notes []footnote
		for _, m := range footnoteRef.FindAllStringSubmatch(html, -1) {
			n, _ := strconv.Atoi(m[1])
			if note, ok := byNumber[n]; ok && !listed[n] {
				listed[n] = true
				notes = append(notes, note)
			}
		}
		w.footnotes(notes)
	}
	start := 0
	for i, b := range doc.blocks {
		if b.kind == nodePageBreak {
			chapter(doc.blocks[start:i])
			w.block(b)
			start = i + 1
		}
	}
	chapter(doc.blocks[start:])
	var rest []footnote
	for _, note := range doc.footnotes {
		if !listed[note.number] {
			rest = append(rest, note)
		}
	}
	w.footnotes(rest)
}

func (w *htmlWriter) footnotes(notes []footnote) {
	if len(notes) == 0 {
		return
	}
	w.b.WriteString("<section class=\"footnotes\">\n<ol>\n")
	for i, note := range notes {
		if note.number == i+1 {
			fmt.Fprintf(&w.b, "<li id=\"fn-%d\">", note.number)
		} else {
			fmt.Fprintf(&w.b, "<li id=\"fn-%d\" value=\"%d\">", note.number, note.number)
		}
		back := fmt.Sprintf("<a class=\"back\" href=\"#fnref-%d\" aria-label=\"Back to text\">↩</a>", note.number)
		if len(note.blocks) == 1 && note.blocks[0].kind == nodeParagraph {
			w.spans(note.blocks[0].text)
			w.b.WriteString(back)
		} else if last := len(note.blocks) - 1; last >= 0 && note.blocks[last].kind == nodeParagraph {
			w.blocks(note.blocks[:last])
			w.b.WriteString("<p>")
			w.spans(note.blocks[last].text)
			w.b.WriteString(back + "</p>\n")
		} else {
			w.blocks(note.blocks)
			w.b.WriteString(back)
		}
		w.b.WriteString("</li>\n")
	}
	w.b.WriteString("</ol>\n</section>\n")
}

const minContentsEntries = 2

func (w *htmlWriter) contents(doc *document) {
	if !doc.toc || len(doc.headings) < minContentsEntries {
		return
	}
	top := 6
	for _, h := range doc.headings {
		top = min(top, h.level)
	}
	title := esc(contentsTitle(doc.language()))
	fmt.Fprintf(&w.b, "<nav class=\"toc\" aria-label=\"%s\">\n<p class=\"toc-title\">%s</p>\n<ul>\n", title, title)
	for _, h := range doc.headings {
		fmt.Fprintf(&w.b, "<li class=\"toc-%d\"><a href=\"#%s\">%s</a></li>\n", h.level-top+1, esc(h.id), esc(h.text))
	}
	w.b.WriteString("</ul>\n</nav>\n")
}

func (w *htmlWriter) blocks(blocks []node) {
	for _, b := range blocks {
		w.block(b)
	}
}

func (w *htmlWriter) block(n node) {
	switch n.kind {
	case nodeParagraph:
		w.b.WriteString("<p>")
		w.spans(n.text)
		w.b.WriteString("</p>\n")
	case nodeHeading:
		fmt.Fprintf(&w.b, "<h%d id=\"%s\">", n.level, esc(n.id))
		w.spans(n.text)
		fmt.Fprintf(&w.b, "</h%d>\n", n.level)
	case nodeRule:
		w.b.WriteString("<hr>\n")
	case nodePageBreak:
		w.b.WriteString("<div class=\"page-break\"></div>\n")
	case nodeFigure:
		fmt.Fprintf(&w.b, "<figure class=\"numbered\" id=\"%s\">", esc(n.id))
		w.spans(n.text)
		w.b.WriteString("<figcaption>")
		if n.callout != "" {
			w.b.WriteString("<span class=\"figure-number\">" + esc(n.callout) + "</span>")
			if len(n.caption) > 0 {
				w.b.WriteString(": ")
			}
		}
		w.spans(n.caption)
		w.b.WriteString("</figcaption></figure>\n")
	case nodeAnchor:
		fmt.Fprintf(&w.b, "<div class=\"note-start\" id=\"%s\"></div>\n", esc(n.id))

	case nodeCode:
		w.code(n)
	case nodePixels:
		fmt.Fprintf(&w.b, "<figure class=\"pixels\"><img alt=\"Pixel art, %d×%d\" width=\"%d\" height=\"%d\" src=\"data:image/png;base64,%s\"></figure>\n",
			n.width, n.height, n.width*pixelDisplayScale(n), n.height*pixelDisplayScale(n), base64.StdEncoding.EncodeToString(n.png))
	case nodeDiagram:
		fmt.Fprintf(&w.b, "<figure class=\"diagram\">%s</figure>\n", n.svg)
	case nodeQuote:
		w.b.WriteString("<blockquote>\n")
		w.blocks(n.children)
		w.b.WriteString("</blockquote>\n")
	case nodeCallout:
		fmt.Fprintf(&w.b, "<aside class=\"callout callout-%s\">\n<p class=\"callout-title\">", esc(n.callout))
		w.spans(n.text)
		w.b.WriteString("</p>\n")
		w.blocks(n.children)
		w.b.WriteString("</aside>\n")
	case nodeList:
		w.list(n)
	case nodeTable:
		w.table(n.table)
	case nodeMath:
		w.mathBlock(n)
	}
}

const (
	longCodeLines = 40
	longTableRows = 25
)

func pixelDisplayScale(n node) int {
	longest := max(n.width, n.height, 1)
	return max(1, min(16, 320/longest))
}

func (w *htmlWriter) code(n node) {
	w.b.WriteString("<pre class=\"code")
	if len(n.code) > longCodeLines {
		w.b.WriteString(" long")
	}
	w.b.WriteString("\"")
	if n.lang != "" {
		fmt.Fprintf(&w.b, " data-lang=\"%s\"", esc(n.lang))
	}
	w.b.WriteString("><code>")
	for i, line := range highlight(n.lang, n.code) {
		if i > 0 {
			w.b.WriteByte('\n')
		}
		for _, token := range line {
			if token.class == "" {
				w.b.WriteString(esc(token.text))
				continue
			}
			fmt.Fprintf(&w.b, "<span class=\"%s\">%s</span>", token.class, esc(token.text))
		}
	}
	w.b.WriteString("</code></pre>\n")
}

func (w *htmlWriter) list(n node) {
	tag := "ul"
	if n.ordered {
		tag = "ol"
	}
	w.b.WriteString("<" + tag)
	if n.loose {
		w.b.WriteString(" class=\"loose\"")
	}
	if n.ordered && n.start != 1 {
		fmt.Fprintf(&w.b, " start=\"%d\"", n.start)
	}
	w.b.WriteString(">\n")
	for _, item := range n.items {
		w.item(item, n.loose)
	}
	w.b.WriteString("</" + tag + ">\n")
}

func (w *htmlWriter) item(item listItem, loose bool) {
	blocks := item.blocks
	switch {
	case item.task && item.done:
		w.b.WriteString("<li class=\"task done\"><input type=\"checkbox\" disabled checked>")
	case item.task:
		w.b.WriteString("<li class=\"task\"><input type=\"checkbox\" disabled>")
	default:
		w.b.WriteString("<li>")
	}
	if len(blocks) > 0 && blocks[0].kind == nodeParagraph && (!loose || item.task) {
		if item.task {
			w.b.WriteString("<span class=\"task-text\">")
			w.spans(blocks[0].text)
			w.b.WriteString("</span>")
		} else {
			w.spans(blocks[0].text)
		}
		blocks = blocks[1:]
		if len(blocks) > 0 {
			w.b.WriteByte('\n')
		}
	}
	w.blocks(blocks)
	w.b.WriteString("</li>\n")
}

var alignClasses = map[sheet.Alignment]string{
	sheet.AlignLeft: "al", sheet.AlignCenter: "ac", sheet.AlignRight: "ar",
}

func (w *htmlWriter) cell(tag string, c tableCell, align sheet.Alignment) {
	var classes []string
	if class := alignClasses[align]; class != "" {
		classes = append(classes, class)
	}
	if c.formula != "" {
		classes = append(classes, "computed")
	}
	w.b.WriteString("<" + tag)
	if len(classes) > 0 {
		fmt.Fprintf(&w.b, " class=\"%s\"", strings.Join(classes, " "))
	}
	if c.formula != "" {
		fmt.Fprintf(&w.b, " title=\"%s\"", esc(c.formula))
	}
	w.b.WriteByte('>')
	w.spans(c.text)
	w.b.WriteString("</" + tag + ">")
}

func (w *htmlWriter) table(t *tableNode) {
	w.b.WriteString("<div class=\"table-wrap\"><table")
	if len(t.rows) > longTableRows {
		w.b.WriteString(" class=\"long\"")
	}
	w.b.WriteString(">\n<thead><tr>")
	for i, c := range t.head {
		w.cell("th", c, t.align[i])
	}
	w.b.WriteString("</tr></thead>\n<tbody>\n")
	for _, row := range t.rows {
		w.b.WriteString("<tr>")
		for i, c := range row {
			w.cell("td", c, t.align[i])
		}
		w.b.WriteString("</tr>\n")
	}
	w.b.WriteString("</tbody>\n</table></div>\n")
}

func (w *htmlWriter) wrap(tag string, children []span) {
	w.b.WriteString("<" + tag + ">")
	w.spans(children)
	w.b.WriteString("</" + tag + ">")
}

func (w *htmlWriter) spans(spans []span) {
	for _, s := range spans {
		w.span(s)
	}
}

func (w *htmlWriter) span(s span) {
	switch s.kind {
	case spanText:
		w.b.WriteString(esc(s.text))
	case spanEntity:
		w.b.WriteString(s.text)
	case spanMath:
		w.b.WriteString(texmath.MathML(s.text, s.display))
	case spanBold:
		w.wrap("strong", s.children)
	case spanItalic:
		w.wrap("em", s.children)
	case spanStrike:
		w.wrap("del", s.children)
	case spanMark:
		w.wrap("mark", s.children)
	case spanCode:
		w.b.WriteString("<code>" + esc(s.text) + "</code>")
	case spanBreak:
		if s.text == "" {
			w.b.WriteString("<br>")
		}
		w.b.WriteByte('\n')
	case spanTag:
		w.b.WriteString("<span class=\"tag\">" + esc(s.text) + "</span>")
	case spanImage:
		src, ok := safeImage(s.href)
		if s.broken {
			w.b.WriteString("<span class=\"missing-picture\" title=\"Picture left out: outside the notes folder or not a picture\">" + esc(s.text) + "</span>")
			return
		}
		if !ok {
			w.b.WriteString(esc(s.text))
			return
		}
		fmt.Fprintf(&w.b, "<img src=\"%s\" alt=\"%s\"", esc(src), esc(s.text))
		w.title(s.title)
		w.b.WriteByte('>')
	case spanLink:
		if s.broken {
			w.b.WriteString("<span class=\"wikilink broken\" title=\"Note not found\">")
			w.spans(s.children)
			w.b.WriteString("</span>")
			return
		}
		fmt.Fprintf(&w.b, "<a href=\"%s\"", esc(safeHref(s.href)))
		w.title(s.title)
		w.b.WriteByte('>')
		w.spans(s.children)
		w.b.WriteString("</a>")
	case spanWiki:
		if s.broken {
			w.b.WriteString("<span class=\"wikilink broken\" title=\"Note not found\">" + esc(s.text) + "</span>")
			return
		}
		fmt.Fprintf(&w.b, "<a class=\"wikilink\" href=\"%s\">%s</a>", esc(s.href), esc(s.text))
	case spanFootnote:
		n := strconv.Itoa(s.number)
		id := ""
		if !w.noteRefs[s.number] {
			w.noteRefs[s.number] = true
			id = " id=\"fnref-" + n + "\""
		}
		w.b.WriteString("<sup class=\"fn\"><a" + id + " href=\"#fn-" + n + "\">" + n + "</a></sup>")
	}
}

func safeImage(src string) (string, bool) { return safeurl.Image(src) }

func (w *htmlWriter) title(title string) {
	if title != "" {
		fmt.Fprintf(&w.b, " title=\"%s\"", esc(title))
	}
}
