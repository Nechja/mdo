package slide

import (
	"errors"
	"strconv"
	"strings"
	"unicode"

	"mdoffice/internal/core/fence"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/pixels"
	"mdoffice/internal/core/sheet"
)

type slideParser struct {
	lines   []string
	spans   [][]markdown.Span
	infos   []markdown.Info
	slide   *Slide
	step    int
	align   Align
	numbers sheet.NumberStyle
	notes   []string
	items   bool
}

func parseSlide(lines []string, align Align, numbers sheet.NumberStyle, inherited Style) *Slide {
	p := &slideParser{lines: lines, slide: &Slide{Text: strings.Join(lines, "\n")}, align: align, numbers: numbers}
	build, _ := ParseBuild(inherited.Value(KeyBuild))
	p.items, p.slide.Build = build.Items, build
	p.tokenize()
	for i := 0; i < len(lines); {
		i = p.block(i)
	}
	p.finish()
	return p.slide
}

func (p *slideParser) tokenize() {
	p.spans = make([][]markdown.Span, len(p.lines))
	p.infos = make([]markdown.Info, len(p.lines))
	var st markdown.State
	for i, line := range p.lines {
		next := ""
		if i+1 < len(p.lines) {
			next = p.lines[i+1]
		}
		p.spans[i], st, p.infos[i] = markdown.TokenizeLine(line, next, st)
	}
}

func (p *slideParser) finish() {
	s := p.slide
	s.Notes = strings.TrimSpace(strings.Join(p.notes, "\n"))
	for _, b := range s.Blocks {
		s.Steps = max(s.Steps, b.Step+max(len(b.Marks)-1, 0))
		for _, item := range b.Items {
			s.Steps = max(s.Steps, item.Step)
		}
	}
	s.Steps++
	if len(s.Blocks) > 0 && s.Blocks[0].Kind == BlockHeading {
		s.Blocks[0].lead = true
	}
	for _, b := range s.Blocks {
		if s.Title != "" {
			break
		}
		switch b.Kind {
		case BlockHeading, BlockParagraph:
			s.Title = plainRuns(b.Text)
		case BlockList:
			if len(b.Items) > 0 {
				s.Title = plainRuns(b.Items[0].Text)
			}
		case BlockQuote:
			if len(b.Text) > 0 {
				s.Title = plainRuns(b.Text)
			} else if len(b.Paras) > 0 {
				s.Title = plainRuns(b.Paras[0])
			}
		}
		s.Title = strings.TrimSpace(s.Title)
	}
	if s.Title == "" && len(s.Blocks) > 0 {
		s.Title = kindTitle(s.Blocks[0])
	}
}

func kindTitle(b Block) string {
	switch {
	case Diagram(b):
		return "Diagram"
	case b.Kind == BlockCode:
		if b.Lang != "" {
			return "Code (" + b.Lang + ")"
		}
		return "Code"
	case b.Kind == BlockTable:
		return "Table"
	case b.Kind == BlockImage:
		return "Image"
	case b.Kind == BlockPixels:
		return "Drawing"
	case b.Kind == BlockMath:
		return "Formula"
	}
	return ""
}

func (p *slideParser) add(b Block) {
	b.Step, b.Align = p.step, p.align
	p.slide.Blocks = append(p.slide.Blocks, b)
}

func (p *slideParser) trimmed(i int) string { return strings.TrimSpace(p.lines[i]) }

func (p *slideParser) block(i int) int {
	info := p.infos[i]
	trimmed := p.trimmed(i)
	switch {
	case info.Block == markdown.BlockFence:
		return p.fence(i)
	case info.Block == markdown.BlockCode:
		return p.indentedCode(i)
	case trimmed == "":
		return i + 1
	case trimmed == "???":
		p.notes = append(p.notes, p.lines[i+1:]...)
		return len(p.lines)
	case strings.HasPrefix(trimmed, "<!--"):
		return p.comment(i)
	case p.notesLead(i):
		return p.notesParagraph(i)
	case info.Quote > 0:
		return p.quote(i)
	case info.Block == markdown.BlockSetextUnderline:
		return i + 1
	case info.Block == markdown.BlockHeading:
		p.add(Block{Kind: BlockHeading, Level: max(1, int(info.Level)), Text: inlineRuns(p.lines[i], p.spans[i], 0)})
		return i + 1
	case info.Block == markdown.BlockRule:
		p.add(Block{Kind: BlockRule})
		return i + 1
	case info.Block == markdown.BlockTable:
		return p.table(i)
	case info.Block == markdown.BlockList:
		return p.list(i)
	case info.Block == markdown.BlockDefinition:
		p.definition(i)
		return i + 1
	case info.Block == markdown.BlockMath:
		return p.math(i)
	}
	return p.paragraph(i)
}

func (p *slideParser) fence(i int) int {
	lang, info := "", ""
	for _, sp := range p.spans[i] {
		if sp.Kind == markdown.KindFenceInfo {
			info = strings.TrimSpace(p.lines[i][sp.Start:sp.End])
			lang, _, _ = strings.Cut(info, " ")
		}
	}
	if open := strings.Index(lang, "{"); open >= 0 {
		lang = lang[:open]
	}
	start, depth := fence.Quotes(p.lines[i])
	indent := leadingWidth(p.lines[i][start:])
	j := i + 1
	for j < len(p.lines) && p.infos[j].Block == markdown.BlockCode {
		j++
	}
	end := j
	if j < len(p.lines) && p.infos[j].Block == markdown.BlockFence {
		end = j + 1
	}
	body := p.lines[i+1 : j]
	if strings.EqualFold(lang, pixels.BlockLanguage) {
		source := dedent(body, indent, depth)
		if art, err := pixels.ParseLines(source); drawable(art, err) {
			p.add(Block{Kind: BlockPixels, Art: art, ArtLines: source})
			return end
		}
	}
	b := Block{Kind: BlockCode, Lang: lang, Code: p.codeRuns(i+1, j, indent, depth), Marks: LineMarks(info)}
	p.add(b)
	if len(b.Marks) > 1 {
		p.step += len(b.Marks) - 1
	}
	return end
}

func LineMarks(info string) [][]int {
	open, end := strings.Index(info, "{"), strings.LastIndex(info, "}")
	if open < 0 || end < open {
		return nil
	}
	var groups [][]int
	for _, group := range strings.Split(info[open+1:end], "|") {
		var lines []int
		for _, part := range strings.Split(group, ",") {
			part = strings.TrimSpace(part)
			if part == "" || part == "*" || part == "0" {
				continue
			}
			from, to, isRange := strings.Cut(part, "-")
			a, err := strconv.Atoi(strings.TrimSpace(from))
			if err != nil || a < 1 {
				return nil
			}
			b := a
			if isRange {
				if b, err = strconv.Atoi(strings.TrimSpace(to)); err != nil || b < a || b-a > 2000 {
					return nil
				}
			}
			for n := a; n <= b; n++ {
				lines = append(lines, n)
			}
		}
		groups = append(groups, lines)
	}
	return groups
}

func drawable(art *pixels.Canvas, err error) bool {
	if art == nil || art.Width() < 1 || art.Height() < 1 {
		return false
	}
	if err == nil {
		return true
	}
	var problems pixels.ParseErrors
	if !errors.As(err, &problems) {
		return false
	}
	for _, problem := range problems {
		if problem.Column > 0 {
			return false
		}
	}
	return !art.ContentBounds().Empty()
}

func (p *slideParser) indentedCode(i int) int {
	j := i
	for j < len(p.lines) && p.infos[j].Block == markdown.BlockCode {
		j++
	}
	_, depth := fence.Quotes(p.lines[i])
	p.add(Block{Kind: BlockCode, Code: p.codeRuns(i, j, 4, depth)})
	return j
}

func leadingWidth(line string) int {
	w := 0
	for _, r := range line {
		switch r {
		case ' ':
			w++
		case '\t':
			w += 4
		default:
			return w
		}
	}
	return w
}

func dedent(lines []string, indent, depth int) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = line[dedentOffset(line, indent, depth):]
	}
	return out
}

func dedentOffset(line string, indent, depth int) int {
	off := 0
	if depth > 0 {
		if pos, ok := fence.StripQuotes(line, depth); ok {
			off = pos
		} else {
			off, _ = fence.Quotes(line)
		}
	}
	for n := 0; off < len(line) && n < indent && line[off] == ' '; n++ {
		off++
	}
	return off
}

func (p *slideParser) codeRuns(first, end, indent, depth int) [][]Run {
	out := make([][]Run, 0, end-first)
	for i := first; i < end; i++ {
		line := p.lines[i]
		off := dedentOffset(line, indent, depth)
		var runs []Run
		pos := off
		emit := func(to int, kind markdown.Kind) {
			if to > pos {
				runs = append(runs, Run{Text: strings.ReplaceAll(line[pos:to], "\t", "    "), Kind: kind})
				pos = to
			}
		}
		for _, sp := range p.spans[i] {
			if sp.End <= pos || !sp.Kind.IsCode() {
				continue
			}
			emit(sp.Start, markdown.KindCodeBlock)
			emit(sp.End, sp.Kind)
		}
		emit(len(line), markdown.KindCodeBlock)
		out = append(out, runs)
	}
	return out
}

func (p *slideParser) comment(i int) int {
	text := strings.TrimPrefix(p.trimmed(i), "<!--")
	j := i
	for !strings.Contains(text, "-->") && j+1 < len(p.lines) {
		j++
		text += "\n" + p.lines[j]
	}
	inner, _, _ := strings.Cut(text, "-->")
	p.directive(strings.TrimSpace(inner))
	return j + 1
}

func (p *slideParser) directive(inner string) {
	key, value, hasValue := strings.Cut(inner, ":")
	key = strings.ToLower(strings.TrimSpace(key))
	value = strings.TrimSpace(value)
	switch key {
	case "pause", "step":
		if len(p.slide.Blocks) > 0 {
			p.step++
		}
	case "build", "_build":
		if !hasValue || value == "" {
			if len(p.slide.Blocks) > 0 {
				p.step++
			}
			return
		}
		build, _ := ParseBuild(value)
		p.items, p.slide.Build = build.Items, build
		p.styleDirective(key, value)
	case "column", "col", "split":
		p.add(Block{Kind: BlockColumnBreak})
	case "layout":
		if layout, ok := parseLayout(value); ok {
			p.slide.Layout, p.slide.layoutSet = layout, true
		}
	case "align":
		if align, ok := parseAlign(value); ok {
			p.align = align
		}
	default:
		if NotesDirective(key) && hasValue {
			p.notes = append(p.notes, value)
		}
		if NotesDirective(key) || !hasValue {
			return
		}
		if _, _, ok := parseStyleDirective(key, value); !ok {
			return
		}
		for _, part := range directiveLines(inner) {
			k, v, _ := strings.Cut(part, ":")
			p.styleDirective(strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v))
		}
	}
}

func (p *slideParser) styleDirective(key, value string) {
	if strings.HasPrefix(key, "_") {
		p.slide.Spot.apply(key, value)
	}
}

func DirectiveProblem(line string) string {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "<!--") || !strings.HasSuffix(t, "-->") {
		return ""
	}
	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(t, "<!--"), "-->"))
	key, value, hasValue := strings.Cut(inner, ":")
	value = strings.TrimSpace(value)
	name := strings.ToLower(strings.TrimSpace(key))
	switch name {
	case "layout", "_layout":
		if _, ok := parseLayout(value); !ok {
			if hint := suggestion(value, layoutNames); hint != "" {
				return "unknown layout " + strconv.Quote(value) + hint
			}
			return "unknown layout " + strconv.Quote(value) + ", pick one with Slide Layout…"
		}
		return ""
	case "align":
		if _, ok := parseAlign(value); !ok {
			return "unknown align " + strconv.Quote(value) + suggestion(value, []string{"left", "center", "right"}) + ", use left, center or right"
		}
		return ""
	case "build", "_build":
		if !hasValue || value == "" {
			return ""
		}
	}
	if !hasValue {
		return ""
	}
	if k, _, ok := parseStyleDirective(name, value); ok {
		return styleProblem(k, value)
	}
	if near, ok := NearDirective(name); ok && !strings.ContainsAny(name, " \t") {
		return "unknown directive " + strconv.Quote(name) + ", did you mean " + near + "?"
	}
	return ""
}

func NearDirective(name string) (string, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	spot := strings.HasPrefix(name, "_")
	bare := strings.TrimPrefix(name, "_")
	if len(bare) < 3 {
		return "", false
	}
	var options []string
	for _, d := range DirectiveNames() {
		if !strings.HasPrefix(d.Name, "_") {
			options = append(options, d.Name)
		}
	}
	if _, ok := styleKeyNamed(bare); ok || contains(options, bare) {
		return "", false
	}
	best, ok := Nearest(bare, options)
	if !ok {
		return "", false
	}
	if spot {
		best = "_" + best
	}
	return best, true
}

func MetaProblem(line string) (key, value, problem string) {
	if line == strings.TrimLeft(line, " \t") {
		return "", "", ""
	}
	key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
	if !ok {
		return "", "", ""
	}
	key, value = strings.ToLower(strings.TrimSpace(key)), unquote(strings.TrimSpace(value))
	switch key {
	case "align":
		if _, ok := parseAlign(value); !ok {
			return key, value, "unknown align " + strconv.Quote(value) + suggestion(value, []string{"left", "center", "right"}) + ", use left, center or right"
		}
		return key, value, ""
	case "theme", "author", "date", "title":
		return key, value, ""
	case "duration":
		if ParseDuration(value) == 0 {
			return key, value, "unknown duration " + strconv.Quote(value) + ", use minutes like 10m or 1h30m"
		}
		return key, value, ""
	case "style", "look":
		return key, value, LookProblem(value)
	}
	if k, _, ok := parseStyleDirective(key, value); ok {
		return key, value, styleProblem(k, value)
	}
	return key, value, ""
}

func (p *slideParser) notesLead(i int) bool {
	if i > 0 && p.trimmed(i-1) != "" {
		return false
	}
	lead, rest := leadOf(p.lines[i])
	return lead == leadNotes || lead == leadNote && rest == ""
}

func (p *slideParser) notesParagraph(i int) int {
	_, first, _ := strings.Cut(p.trimmed(i), ":")
	if first = strings.TrimSpace(first); first != "" {
		p.notes = append(p.notes, first)
	}
	p.notes = append(p.notes, p.lines[i+1:]...)
	return len(p.lines)
}

func (p *slideParser) quote(i int) int {
	b := Block{Kind: BlockQuote}
	var para []Run
	flush := func() {
		if len(para) > 0 {
			b.Paras = append(b.Paras, para)
			para = nil
		}
	}
	j := i
	for ; j < len(p.lines) && p.infos[j].Quote > 0; j++ {
		spans := p.spans[j]
		if callout, ok := calloutKind(p.lines[j], spans); ok && j == i {
			b.Callout = callout
			b.Text = inlineRuns(p.lines[j], spans, 0)
			if len(b.Text) == 0 {
				b.Text = []Run{{Text: titleCase(callout)}}
			}
			continue
		}
		runs := inlineRuns(p.lines[j], spans, 0)
		switch {
		case len(runs) == 0:
			flush()
		case hasKind(spans, markdown.KindListMarker):
			flush()
			para = append([]Run{{Text: "• ", Kind: markdown.KindListMarker}}, runs...)
			flush()
		default:
			para = joinRuns(para, runs)
		}
	}
	flush()
	p.add(b)
	return j
}

func calloutKind(line string, spans []markdown.Span) (string, bool) {
	for _, sp := range spans {
		if sp.Kind == markdown.KindCalloutMarker {
			kind := strings.Trim(line[sp.Start:sp.End], "[]!+- ")
			return strings.ToLower(kind), true
		}
	}
	return "", false
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func hasKind(spans []markdown.Span, kind markdown.Kind) bool {
	for _, sp := range spans {
		if sp.Kind == kind {
			return true
		}
	}
	return false
}

func (p *slideParser) isListLine(i int) bool {
	return i < len(p.lines) && p.infos[i].Block == markdown.BlockList && p.infos[i].Quote == 0 &&
		hasKind(p.spans[i], markdown.KindListMarker)
}

func (p *slideParser) pauseLine(i int) bool {
	if i >= len(p.lines) {
		return false
	}
	t := strings.ToLower(strings.Join(strings.Fields(p.trimmed(i)), ""))
	return t == "<!--pause-->" || t == "<!--step-->" || t == "<!--build-->"
}

func (p *slideParser) nextListLine(i int) (int, int, bool) {
	pauses := 0
	for j := i; j < len(p.lines); j++ {
		switch {
		case p.trimmed(j) == "":
		case p.pauseLine(j):
			pauses++
		case p.isListLine(j):
			return j, pauses, true
		default:
			return 0, 0, false
		}
	}
	return 0, 0, false
}

func (p *slideParser) list(i int) int {
	b := Block{Kind: BlockList}
	var indents []int
	blockStep := p.step
	for i < len(p.lines) {
		if p.isListLine(i) {
			if p.items && (len(b.Items) > 0 || len(p.slide.Blocks) > 0) && p.topLevel(i, indents) {
				p.step++
			}
			b.Items = append(b.Items, p.listItem(i, &indents))
			i++
			continue
		}
		if p.listContinuation(i) && len(b.Items) > 0 {
			last := &b.Items[len(b.Items)-1]
			last.Text = joinRuns(last.Text, inlineRuns(p.lines[i], p.spans[i], 0))
			i++
			continue
		}
		next, pauses, ok := p.nextListLine(i)
		if !ok {
			break
		}
		p.step += pauses
		i = next
	}
	b.Step, b.Align = blockStep, p.align
	p.slide.Blocks = append(p.slide.Blocks, b)
	return i
}

func (p *slideParser) topLevel(i int, indents []int) bool {
	return len(indents) == 0 || leadingWidth(p.lines[i]) <= indents[0]
}

func (p *slideParser) listContinuation(i int) bool {
	if p.trimmed(i) == "" || p.infos[i].Quote > 0 || strings.HasPrefix(p.trimmed(i), "<!--") {
		return false
	}
	block := p.infos[i].Block
	return (block == markdown.BlockList || block == markdown.BlockParagraph) && leadingWidth(p.lines[i]) > 0
}

func (p *slideParser) listItem(i int, indents *[]int) Item {
	line, spans := p.lines[i], p.spans[i]
	indent := leadingWidth(line)
	stack := *indents
	for len(stack) > 0 && stack[len(stack)-1] > indent {
		stack = stack[:len(stack)-1]
	}
	if len(stack) == 0 || stack[len(stack)-1] < indent {
		stack = append(stack, indent)
	}
	*indents = stack
	item := Item{Depth: len(stack) - 1, Step: p.step}
	from := 0
	for _, sp := range spans {
		switch sp.Kind {
		case markdown.KindListMarker:
			if from == 0 {
				item.Marker = line[sp.Start:sp.End]
				item.Ordered = len(item.Marker) > 1
				from = sp.End
			}
		case markdown.KindTaskUnchecked:
			item.Task, from = TaskOpen, sp.End
		case markdown.KindTaskChecked:
			item.Task, from = TaskDone, sp.End
		}
		if sp.Start > from && from > 0 {
			break
		}
	}
	item.Text = inlineRuns(line, spans, from)
	return item
}

func (p *slideParser) table(i int) int {
	j := i
	for j < len(p.lines) && p.infos[j].Block == markdown.BlockTable {
		j++
	}
	lines := p.lines[i:j]
	parsed, ok := markdown.TableAt(markdown.Lines(lines), 0)
	if !ok || len(parsed.Rows) == 0 {
		return p.paragraphRange(i, j)
	}
	computed, _ := sheet.ParseTable(lines, sheet.WithNumbers(p.numbers))
	t := &Table{Align: parsed.Align}
	for r, row := range parsed.Rows {
		cells := make([]TableCell, len(row))
		for c, text := range row {
			ref := sheet.Ref{Col: c, Row: r}
			if computed != nil && computed.Contains(ref) && computed.IsFormula(ref) {
				cells[c] = TableCell{Text: []Run{{Text: computed.Display(ref)}}, Computed: true}
				continue
			}
			cells[c] = TableCell{Text: inlineText(text)}
		}
		t.Rows = append(t.Rows, cells)
	}
	p.add(Block{Kind: BlockTable, Table: t})
	return j
}

func (p *slideParser) definition(i int) {
	spans := p.spans[i]
	if len(spans) == 0 || spans[0].Kind != markdown.KindFootnote {
		return
	}
	label := footnoteLabel(p.lines[i][spans[0].Start:spans[0].End])
	text := inlineRuns(p.lines[i], spans[1:], spans[0].End)
	p.slide.Footnotes = append(p.slide.Footnotes, Footnote{Label: label, Text: text})
}

func (p *slideParser) math(i int) int {
	j := i
	var lines [][]Run
	for ; j < len(p.lines) && p.infos[j].Block == markdown.BlockMath; j++ {
		text := strings.TrimSpace(strings.ReplaceAll(p.lines[j], "$$", ""))
		if text != "" {
			lines = append(lines, []Run{{Text: text, Kind: markdown.KindMath}})
		}
	}
	p.add(Block{Kind: BlockMath, Code: lines})
	return max(j, i+1)
}

func (p *slideParser) paragraphEnd(i int) int {
	j := i + 1
	for j < len(p.lines) {
		info := p.infos[j]
		t := p.trimmed(j)
		plain := info.Block == markdown.BlockParagraph || info.Block == markdown.BlockHTML
		if !plain || info.Quote > 0 || t == "" || t == "???" || strings.HasPrefix(t, "<!--") {
			break
		}
		j++
	}
	return j
}

func (p *slideParser) paragraph(i int) int {
	return p.paragraphRange(i, p.paragraphEnd(i))
}

func (p *slideParser) paragraphRange(i, j int) int {
	var runs []Run
	for k := i; k < j; k++ {
		runs = joinRuns(runs, inlineRuns(p.lines[k], p.spans[k], 0))
	}
	scale := 0
	if n := len(runs); n > 1 {
		if pct, ok := sizeHint(runs[n-1].Text); ok && picturesOnly(runs[:n-1]) {
			runs, scale = runs[:n-1], pct
		}
	}
	switch {
	case len(runs) == 0:
	case picturesOnly(runs):
		p.addPictures(runs, scale)
	default:
		if pictures, text := leadingPictures(runs); len(pictures) > 0 {
			p.addPictures(pictures, 0)
			runs = text
		}
		p.add(Block{Kind: BlockParagraph, Text: runs})
	}
	return j
}

func (p *slideParser) addPictures(runs []Run, scale int) {
	var row []Block
	for _, r := range runs {
		if r.Image() {
			row = append(row, Block{Kind: BlockImage, Text: []Run{r}, Source: r.URL, Step: p.step, Align: p.align, Scale: scale})
		}
	}
	if len(row) == 1 {
		p.add(row[0])
		return
	}
	p.add(Block{Kind: BlockImage, Row: row})
}

func leadingPictures(runs []Run) (pictures, text []Run) {
	i := 0
	for i < len(runs) && (runs[i].Image() || strings.TrimSpace(runs[i].Text) == "" && runs[i].URL == "") {
		i++
	}
	if i == len(runs) || !picturesOnly(runs[:i]) {
		return nil, runs
	}
	text = append([]Run(nil), runs[i:]...)
	text[0].Text = strings.TrimLeft(text[0].Text, " \t")
	return runs[:i], text
}

func picturesOnly(runs []Run) bool {
	pictures := 0
	for _, r := range runs {
		switch {
		case r.Image():
			pictures++
		case strings.TrimSpace(r.Text) != "" || r.URL != "":
			return false
		}
	}
	return pictures > 0
}

func sizeHint(text string) (int, bool) {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "{") || !strings.HasSuffix(t, "}") {
		return 0, false
	}
	t = strings.TrimSpace(t[1 : len(t)-1])
	key, value, ok := strings.Cut(t, "=")
	if !ok {
		return 0, false
	}
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "width", "w", "size", "scale":
	default:
		return 0, false
	}
	value = strings.TrimSuffix(strings.TrimSpace(value), "%")
	n, err := strconv.Atoi(value)
	if err != nil || n < 5 || n > 100 {
		return 0, false
	}
	return n, true
}
