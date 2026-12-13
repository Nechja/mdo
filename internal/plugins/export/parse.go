package export

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/diagram"
	"mdoffice/internal/core/fence"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/pixels"
	"mdoffice/internal/core/sheet"
)

type parser struct {
	opts       Options
	noteLines  map[string][]string
	noteOrder  []string
	numbers    map[string]int
	slugs      map[string]int
	headings   []tocEntry
	digits     sheet.NumberStyle
	source     string
	sources    map[string]*sourceAnchors
	figures    map[string]int
	figureWord string
}

type sourceAnchors struct {
	id       string
	headings []tocEntry
}

var (
	headingPattern = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$`)
	rulePattern    = regexp.MustCompile(`^ {0,3}(?:(?:\*[ \t]*){3,}|(?:-[ \t]*){3,}|(?:_[ \t]*){3,})$`)
	listPattern    = regexp.MustCompile(`^( *)([-*+]|\d{1,9}[.)])(?:[ \t]+(.*))?$`)
	taskPattern    = regexp.MustCompile(`^\[([ xX])\][ \t]+(.*)$`)
	notePattern    = regexp.MustCompile(`^\[\^([^\]\s]+)\]:[ \t]*(.*)$`)
	calloutPattern = regexp.MustCompile(`^\[!([a-zA-Z]+)\][+-]?[ \t]*(.*)$`)
	setextPattern  = regexp.MustCompile(`^ {0,3}(=+|-+)[ \t]*$`)
)

const (
	commentOpen = "<!--"
	pageBreak   = "\f"
	sourceMark  = "\x1e"
)

var pageBreakPattern = regexp.MustCompile(`(?i)^ {0,3}(?:<!--\s*page\s*break\s*-->|\\pagebreak|\\newpage|<div\s+style\s*=\s*"\s*(?:page-break-(?:after|before)\s*:\s*always|break-(?:after|before)\s*:\s*page)\s*;?\s*"\s*>\s*</div>)\s*$`)

func sourceLine(file string) string { return sourceMark + file }

func isControl(line string) bool { return line == pageBreak || strings.HasPrefix(line, sourceMark) }

func slug(text string) string { return mdlink.Slug(text) }

func unescapeEntity(s string) string { return html.UnescapeString(s) }

func Parse(lines []string, opts Options) *document {
	if opts.PixelScale <= 0 {
		opts.PixelScale = 8
	}
	p := &parser{opts: opts, noteLines: map[string][]string{}, numbers: map[string]int{}, slugs: map[string]int{}, sources: map[string]*sourceAnchors{}}
	doc := &document{}
	if len(lines) > 0 {
		lines = append([]string{strings.TrimPrefix(lines[0], "\ufeff")}, lines[1:]...)
	}
	p.digits = sheet.DocumentNumbers(lines, opts.Numbers)
	if fm, ok := mdlink.ParseFrontMatter(strings.Join(lines, "\n")); ok && fm.Present {
		doc.subtitle = strings.TrimSpace(fm.Title)
		doc.author = strings.Join(fm.Fields["author"], ", ")
		if doc.author == "" {
			doc.author = strings.Join(fm.Fields["authors"], ", ")
		}
		if date := fm.Fields["date"]; len(date) > 0 {
			doc.date = date[0]
		}
		doc.lang = frontMatterLanguage(fm)
		lines = lines[min(len(lines), fm.EndLine+1):]
	}
	if doc.author == "" {
		doc.author = opts.Author
	}
	if doc.date == "" {
		doc.date = opts.Date
	}
	if doc.subtitle == "" {
		doc.subtitle = opts.Subtitle
	}
	if doc.lang == "" {
		doc.lang = opts.Language
	}
	p.figures, p.figureWord = scanFigures(lines), figureWord(doc.language())
	lines = p.extractFootnotes(markPageBreaks(lines))
	p.source = ""
	doc.blocks = p.blocks(lines)
	doc.toc, doc.headings, doc.titlePage, doc.chapterNotes = opts.TOC, p.headings, opts.TitlePage, opts.ChapterNotes
	for i := 0; i < len(p.noteOrder); i++ {
		key := p.noteOrder[i]
		source, id, _ := strings.Cut(key, "\x00")
		p.source = source
		doc.footnotes = append(doc.footnotes, footnote{id: id, source: source, number: i + 1, blocks: p.blocks(p.noteLines[key])})
	}
	p.linkSources(doc)
	doc.title = documentTitle(doc, opts)
	return doc
}

func markPageBreaks(lines []string) []string {
	for i := 0; i < len(lines); i++ {
		if f, ok := openFence(lines[i]); ok {
			i, _ = fenceEnd(lines, i, f)
			continue
		}
		if pageBreakPattern.MatchString(lines[i]) {
			lines[i] = pageBreak
		}
	}
	return lines
}

func footnoteKey(source, id string) string { return source + "\x00" + id }

func documentTitle(doc *document, opts Options) string {
	heading := ""
	for _, b := range doc.blocks {
		if b.kind == nodeHeading && b.level == 1 {
			heading = plainText(b.text)
			break
		}
	}
	title := doc.subtitle
	if title == heading {
		doc.subtitle = ""
	}
	switch {
	case opts.Title != "":
		return opts.Title
	case title != "":
		return title
	case heading != "":
		return heading
	}
	return opts.Name
}

func (d *document) byline() string {
	parts := make([]string, 0, 2)
	for _, part := range []string{d.author, d.date} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, " · ")
}

func (p *parser) noteNumber(key string) int {
	if n, ok := p.numbers[key]; ok {
		return n
	}
	if n, ok := p.sameNote(key); ok {
		p.numbers[key] = n
		return n
	}
	p.noteOrder = append(p.noteOrder, key)
	p.numbers[key] = len(p.noteOrder)
	return len(p.noteOrder)
}

func (p *parser) sameNote(key string) (int, bool) {
	_, id, _ := strings.Cut(key, "\x00")
	body := strings.Join(p.noteLines[key], "\n")
	for _, other := range p.noteOrder {
		if _, otherID, _ := strings.Cut(other, "\x00"); otherID == id && strings.Join(p.noteLines[other], "\n") == body {
			return p.numbers[other], true
		}
	}
	return 0, false
}

func openFence(line string) (fence.Fence, bool) { return fence.Parse(line) }

func fenceEnd(lines []string, start int, f fence.Fence) (end int, closed bool) {
	for j := start + 1; j < len(lines); j++ {
		if f.ClosedBy(lines[j]) {
			return j, true
		}
	}
	return len(lines), false
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

func indentUpTo(line string, limit int) int {
	n := 0
	for n < limit && n < len(line) && line[n] == ' ' {
		n++
	}
	return n
}

func stripIndent(line string, n int) string {
	return line[indentUpTo(line, n):]
}

func isBlank(line string) bool {
	if line == "" {
		return true
	}
	if isControl(line) {
		return false
	}
	if last := line[len(line)-1]; last < utf8.RuneSelf && !unicode.IsSpace(rune(last)) {
		return false
	}
	return strings.TrimSpace(line) == ""
}

type tableHint uint8

const (
	hintPipe tableHint = 1 << iota
	hintDelimiter
)

func tableHints(lines []string) []tableHint {
	hints := make([]tableHint, len(lines))
	for i, line := range lines {
		if strings.IndexByte(line, '|') >= 0 {
			hints[i] |= hintPipe
		}
		if strings.IndexByte(line, '-') >= 0 && (strings.Trim(line, " \t\r\v\f|:->") == "" || hasNonASCII(line)) {
			hints[i] |= hintDelimiter
		}
	}
	return hints
}

func hasNonASCII(line string) bool {
	for i := 0; i < len(line); i++ {
		if line[i] >= utf8.RuneSelf {
			return true
		}
	}
	return false
}

func mayHoldTable(hints []tableHint) bool {
	for i := 0; i+1 < len(hints); i++ {
		if hints[i]&hintPipe != 0 && hints[i+1]&hintDelimiter != 0 {
			return true
		}
	}
	return false
}

func (p *parser) extractFootnotes(lines []string) []string {
	var kept []string
	for i := 0; i < len(lines); i++ {
		if source, ok := strings.CutPrefix(lines[i], sourceMark); ok {
			p.source = source
			kept = append(kept, lines[i])
			continue
		}
		if f, ok := openFence(lines[i]); ok {
			end, _ := fenceEnd(lines, i, f)
			end = min(end, len(lines)-1)
			kept = append(kept, lines[i:end+1]...)
			i = end
			continue
		}
		m := notePattern.FindStringSubmatch(lines[i])
		if m == nil {
			kept = append(kept, lines[i])
			continue
		}
		body := []string{m[2]}
		j := i + 1
		for ; j < len(lines); j++ {
			blank := strings.TrimSpace(lines[j]) == ""
			if blank && j+1 < len(lines) && indentOf(lines[j+1]) >= 2 && strings.TrimSpace(lines[j+1]) != "" {
				body = append(body, "")
				continue
			}
			if blank || indentOf(lines[j]) < 2 {
				break
			}
			body = append(body, stripIndent(lines[j], 4))
		}
		if _, dup := p.noteLines[footnoteKey(p.source, m[1])]; !dup {
			p.noteLines[footnoteKey(p.source, m[1])] = body
		}
		i = j - 1
	}
	return kept
}

func (p *parser) blocks(lines []string) []node {
	return p.blocksWith(lines, tableHints(lines))
}

func (p *parser) blocksWith(lines []string, hints []tableHint) []node {
	book, tables := p.parseTableBook(lines, hints)
	var out []node
	for i := 0; i < len(lines); {
		nodes, next := p.parseBlockAt(lines, hints, book, tables, i)
		out = append(out, nodes...)
		i = next
	}
	return out
}

func (p *parser) parseTableBook(lines []string, hints []tableHint) (*sheet.Workbook, map[int]int) {
	book := &sheet.Workbook{}
	if mayHoldTable(hints) {
		book = sheet.ParseDocument(lines, sheet.WithNumbers(p.digits))
	}
	tables := map[int]int{}
	for t := 0; t < book.Tables(); t++ {
		tables[book.Span(t).First] = t
	}
	return book, tables
}

func (p *parser) parseBlockAt(lines []string, hints []tableHint, book *sheet.Workbook, tables map[int]int, i int) ([]node, int) {
	line := lines[i]
	if line == pageBreak {
		return []node{{kind: nodePageBreak}}, i + 1
	}
	if source, ok := strings.CutPrefix(line, sourceMark); ok {
		if anchor, ok := p.enterSource(source); ok {
			return []node{anchor}, i + 1
		}
		return nil, i + 1
	}
	if isBlank(line) {
		return nil, i + 1
	}
	if f, ok := openFence(line); ok {
		end, closed := fenceEnd(lines, i, f)
		next := end
		if closed {
			next++
		}
		return []node{p.fenced(f, lines[i+1:end])}, next
	}
	if t, ok := tables[i]; ok {
		return []node{p.table(book.Sheet(t))}, book.Span(t).End
	}
	if next, ok := commentEnd(lines, i); ok {
		return nil, next
	}
	if math, next, ok := p.mathBlock(lines, i); ok {
		return math, next
	}
	if m := headingPattern.FindStringSubmatch(line); m != nil {
		return []node{p.heading(len(m[1]), m[2])}, i + 1
	}
	if rulePattern.MatchString(line) {
		return []node{{kind: nodeRule}}, i + 1
	}
	if isQuoteLine(line) {
		end := i
		for end < len(lines) && isQuoteLine(lines[end]) {
			end++
		}
		return []node{p.quote(lines[i:end])}, end
	}
	if indentUpTo(line, 4) <= 3 && listPattern.MatchString(line) {
		list, next := p.list(lines, hints, i)
		return []node{list}, next
	}
	if fig, ok := p.figure(lines, i); ok {
		return []node{fig}, i + 1
	}
	block, next := p.paragraph(lines, i, tables)
	return []node{block}, next
}

func commentEnd(lines []string, i int) (next int, ok bool) {
	if !strings.HasPrefix(strings.TrimSpace(lines[i]), commentOpen) {
		return i, false
	}
	for j := i; j < len(lines); j++ {
		if at := strings.Index(lines[j], "-->"); at >= 0 {
			return j + 1, strings.TrimSpace(lines[j][at+3:]) == ""
		}
	}
	return i, false
}

func (p *parser) heading(level int, text string) node {
	spans := p.inline(strings.TrimSpace(text))
	id := slug(plainText(spans))
	if id == "" {
		id = "section"
	}
	id = p.uniqueID(id)
	entry := tocEntry{level: level, id: id, text: plainText(spans)}
	p.headings = append(p.headings, entry)
	if anchors := p.sources[p.source]; anchors != nil {
		anchors.headings = append(anchors.headings, entry)
	}
	return node{kind: nodeHeading, level: level, text: spans, id: id}
}

func (p *parser) fenced(f fence.Fence, body []string) node {
	code := make([]string, len(body))
	for i, line := range body {
		code[i] = stripIndent(line, f.Indent)
	}
	if f.Language == pixels.BlockLanguage {
		if canvas, _ := pixels.ParseLines(code); canvas != nil && canvas.Width() > 0 && canvas.Height() > 0 {
			if png, err := pixels.EncodePNG(canvas, p.opts.PixelScale); err == nil {
				return node{kind: nodePixels, png: png, width: canvas.Width(), height: canvas.Height()}
			}
		}
	}
	if f.Language == diagram.Language {
		return node{kind: nodeDiagram, svg: diagram.SVG(code, diagram.SVGOptions{CSS: true}), code: diagram.Text(code, false)}
	}
	return node{kind: nodeCode, lang: f.Language, code: code}
}

func (p *parser) table(s *sheet.Sheet) node {
	t := &tableNode{}
	cell := func(ref sheet.Ref) tableCell {
		if s.IsFormula(ref) {
			return tableCell{text: []span{{kind: spanText, text: s.Display(ref)}}, formula: strings.TrimSpace(s.Text(ref))}
		}
		return tableCell{text: p.inline(strings.TrimSpace(strings.ReplaceAll(s.Text(ref), `\|`, "|")))}
	}
	for col := 0; col < s.Columns(); col++ {
		t.align = append(t.align, s.Alignment(col))
		t.head = append(t.head, cell(sheet.Ref{Col: col}))
	}
	for row := 1; row < s.Rows(); row++ {
		cells := make([]tableCell, s.Columns())
		for col := range cells {
			cells[col] = cell(sheet.Ref{Col: col, Row: row})
		}
		t.rows = append(t.rows, cells)
	}
	return node{kind: nodeTable, table: t}
}

func isQuoteLine(line string) bool {
	indent := indentUpTo(line, 4)
	return indent <= 3 && strings.HasPrefix(line[indent:], ">")
}

func (p *parser) quote(lines []string) node {
	inner := make([]string, len(lines))
	for i, line := range lines {
		inner[i] = strings.TrimPrefix(strings.TrimPrefix(strings.TrimLeft(line, " "), ">"), " ")
	}
	if m := calloutPattern.FindStringSubmatch(inner[0]); m != nil {
		kind := strings.ToLower(m[1])
		title := strings.TrimSpace(m[2])
		if title == "" {
			title = strings.ToUpper(kind[:1]) + kind[1:]
		}
		return node{kind: nodeCallout, callout: kind, text: p.inline(title), children: p.blocks(inner[1:])}
	}
	return node{kind: nodeQuote, children: p.blocks(inner)}
}

type listMarker struct {
	indent  int
	content int
	ordered bool
	number  int
	rest    string
}

func parseMarker(line string) (listMarker, bool) {
	m := listPattern.FindStringSubmatch(line)
	if m == nil {
		return listMarker{}, false
	}
	marker := listMarker{indent: len(m[1]), rest: m[3]}
	marker.content = len(line) - len(m[3])
	if m[3] == "" {
		marker.content = len(m[1]) + len(m[2]) + 1
	}
	if len(m[2]) > 1 {
		marker.ordered = true
		marker.number, _ = strconv.Atoi(m[2][:len(m[2])-1])
	}
	return marker, true
}

func (p *parser) startsBlock(line string) bool {
	if isControl(line) {
		return true
	}
	if _, ok := openFence(line); ok {
		return true
	}
	if mathOpening(line) {
		return true
	}
	return headingPattern.MatchString(line) || rulePattern.MatchString(line) || isQuoteLine(line)
}

func (p *parser) list(lines []string, hints []tableHint, start int) (node, int) {
	first, _ := parseMarker(lines[start])
	list := node{kind: nodeList, ordered: first.ordered, start: first.number}
	i := start
	for i < len(lines) {
		marker, ok := parseMarker(lines[i])
		if !ok || marker.indent > first.indent+1 || marker.indent < first.indent || marker.ordered != first.ordered {
			break
		}
		body := []string{marker.rest}
		j := i + 1
		for ; j < len(lines); j++ {
			line := lines[j]
			if isBlank(line) {
				k := j
				for k < len(lines) && isBlank(lines[k]) {
					k++
				}
				if k < len(lines) && indentUpTo(lines[k], first.indent+2) > first.indent+1 {
					body = append(body, "")
					continue
				}
				break
			}
			if indentUpTo(line, first.indent+2) <= first.indent+1 {
				if _, isItem := parseMarker(line); isItem || p.startsBlock(line) || isBlank(lines[j-1]) {
					break
				}
				body = append(body, strings.TrimLeft(line, " "))
				continue
			}
			body = append(body, stripIndent(line, marker.content))
		}
		item := listItem{}
		if m := taskPattern.FindStringSubmatch(body[0]); m != nil {
			item.task, item.done = true, m[1] != " "
			body[0] = m[2]
		}
		item.blocks = p.blocksWith(body, hints[i:j])
		list.items = append(list.items, item)
		i = j
		k := j
		for k < len(lines) && isBlank(lines[k]) {
			k++
		}
		if next, ok := parseMarker(at(lines, k)); ok && k > j && next.indent >= first.indent && next.indent <= first.indent+1 && next.ordered == first.ordered {
			list.loose = true
			i = k
		}
	}
	for _, item := range list.items {
		paragraphs := 0
		for _, b := range item.blocks {
			if b.kind == nodeParagraph {
				paragraphs++
			}
		}
		if paragraphs > 1 {
			list.loose = true
		}
	}
	return list, i
}

func at(lines []string, i int) string {
	if i < 0 || i >= len(lines) {
		return ""
	}
	return lines[i]
}

func (p *parser) paragraph(lines []string, start int, tables map[int]int) (node, int) {
	end := start + 1
	for ; end < len(lines); end++ {
		line := lines[end]
		if isBlank(line) {
			break
		}
		if m := setextPattern.FindStringSubmatch(line); m != nil {
			level := 2
			if m[1][0] == '=' {
				level = 1
			}
			return p.heading(level, joinParagraph(lines[start:end])), end + 1
		}
		if _, isTable := tables[end]; isTable || p.startsBlock(line) {
			break
		}
		if indentUpTo(line, 4) > 3 {
			continue
		}
		if marker, ok := parseMarker(line); ok && marker.indent <= 3 && marker.rest != "" && (!marker.ordered || marker.number == 1) {
			break
		}
	}
	return node{kind: nodeParagraph, text: p.inline(joinParagraph(lines[start:end]))}, end
}

func joinParagraph(lines []string) string {
	trimmed := make([]string, len(lines))
	for i, line := range lines {
		trimmed[i] = strings.TrimLeft(line, " \t")
	}
	return strings.TrimRight(strings.Join(trimmed, "\n"), " \t")
}

func (p *parser) uniqueID(id string) string {
	p.slugs[id]++
	if n := p.slugs[id]; n > 1 {
		id += "-" + strconv.Itoa(n-1)
	}
	return id
}
