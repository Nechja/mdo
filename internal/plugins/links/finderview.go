package links

import (
	"fmt"
	"mdoffice/internal/core/vault"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/editor"
)

const (
	finderPreviewMinWidth = 78
	finderGutter          = 5
)

type finderPreview struct {
	path       string
	generation int
	lines      []string
	scroll     int
	tokensTop  int
	tokens     []tokenLine
	tokensFor  string
}

func (f *finder) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	if w < 20 || h < 5 {
		return
	}
	f.drawModes(c.Sub(draw.Rect{W: w, H: 1}))
	f.drawQuery(c.Sub(draw.Rect{Y: 1, W: w, H: 1}), focused)
	rule := c.StyleOn(theme.DialogBorder, theme.Dialog)
	c.FillWith(draw.Rect{Y: 2, W: w, H: 1}, c.Icon(icons.BorderHorizontal), rule)
	bodyH := h - 4
	body := draw.Rect{Y: 3, W: w, H: bodyH}
	listW := w
	if w >= finderPreviewMinWidth {
		listW = min(max(w*2/5, 34), 56)
		c.Set(listW, 2, c.Icon(icons.JunctionTop), 1, rule)
		for y := 0; y < bodyH; y++ {
			c.Set(listW, 3+y, c.Icon(icons.BorderVertical), 1, rule)
		}
		f.drawPreview(c.Sub(draw.Rect{X: listW + 1, Y: 3, W: w - listW - 1, H: bodyH}))
	}
	f.drawList(c.Sub(draw.Rect{Y: body.Y, W: listW, H: bodyH}))
	f.drawHints(c.Sub(draw.Rect{Y: h - 1, W: w, H: 1}))
}

func modeLabel(mode finderMode, compact bool) string {
	spec := finderModes[mode]
	switch {
	case spec.prefix == "":
		return " " + spec.title + " "
	case compact:
		return " " + spec.prefix + " "
	}
	return " " + spec.prefix + " " + spec.title + " "
}

func (f *finder) modeLabels(width int) []string {
	labels := make([]string, modeCount)
	total := 1
	for mode := range finderModes {
		labels[mode] = modeLabel(finderMode(mode), false)
		total += draw.TextWidth(labels[mode]) + 1
	}
	if total <= width {
		return labels
	}
	for mode := range finderModes {
		labels[mode] = modeLabel(finderMode(mode), finderMode(mode) != f.mode)
	}
	return labels
}

func (f *finder) drawModes(c draw.Canvas) {
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	active := c.Style(theme.PickerItemSelected).With(draw.Bold)
	x := 1
	for mode, label := range f.modeLabels(c.Width()) {
		width := draw.TextWidth(label)
		if x+width > c.Width() {
			break
		}
		st := muted
		if finderMode(mode) == f.mode {
			st = active
		}
		c.Text(x, 0, label, st)
		target := finderMode(mode)
		c.OnMouse(draw.Rect{X: x, W: width, H: 1}, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				f.setMode(target, f.input.Value())
			}
		})
		x += width + 1
	}
}

func (f *finder) drawQuery(c draw.Canvas, focused bool) {
	w := c.Width()
	c.Fill(c.Bounds(), c.Style(theme.Input))
	summary := f.summary
	if f.input.Value() != f.answered || f.mode != f.answeredMode {
		summary = ""
		if f.running {
			summary = c.Icons().Label("Searching…")
		}
	}
	inputW := w - 2
	if summaryW := draw.TextWidth(summary); summaryW > 0 && w-summaryW-4 >= 24 {
		c.TextRight(w-1, 0, summary, c.Style(theme.InputPlaceholder))
		inputW = w - summaryW - 4
	}
	f.input.Prefix = c.Icon(icons.Search) + " "
	f.input.Draw(c.Sub(draw.Rect{X: 1, W: inputW, H: 1}), focused)
}

func (f *finder) drawHints(c draw.Canvas) {
	w := c.Width()
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	hint := "Enter open · Alt+Enter keep open · Tab mode"
	if f.mode == modeText {
		hint = "Enter open · Ctrl+R replace in all · Tab mode"
	}
	keys := c.Icons().Label(hint)
	keysW := draw.TextWidth(keys)
	left := w - 2
	if w-keysW-4 >= 30 {
		c.TextRight(w-1, 0, keys, muted)
		left = w - keysW - 4
	}
	c.TextTruncated(1, 0, left, c.Icons().Label(finderModes[f.mode].syntax), muted)
}

func (f *finder) clampScroll(height int) {
	if height != f.listH {
		f.listH, f.reveal = height, true
	}
	if f.reveal && f.selected >= 0 {
		if f.selected < f.offset {
			f.offset = f.selected
			if f.offset > 0 && !f.rows[f.offset-1].selectable() {
				f.offset--
			}
		}
		if f.selected >= f.offset+height {
			f.offset = f.selected - height + 1
		}
	}
	f.reveal = false
	f.offset = max(0, min(f.offset, len(f.rows)-height))
}

func (f *finder) emptyMessage() (title, advice string) {
	query := strings.TrimSpace(f.input.Value())
	switch {
	case !f.loaded || (f.running && f.input.Value() != f.answered):
		return f.p.h.Icons().Label("Searching…"), ""
	case f.p.sync.generation == 0 || query == "" && f.p.activeNoteInVault():
		return f.p.h.Icons().Label("Reading your notes…"), "Results appear as soon as the notes are read."
	case query == "" && f.mode == modeTags:
		return "No tags in these notes yet", "Write #tag in a note to create one."
	case query == "":
		return "No notes in this folder yet", ""
	case f.mode == modeTags:
		return "No tags match “" + query + "”", ""
	case f.mode == modeHeadings:
		return "No headings match “" + query + "”", ""
	}
	return "No results for “" + query + "”", "Try fewer words, or press Tab to search note names."
}

func (f *finder) drawList(c draw.Canvas) {
	w, h := c.Size()
	base := c.Style(theme.PickerItem)
	c.Fill(c.Bounds(), base)
	muted := base.WithFG(c.Style(theme.TextMuted).FG)
	if len(f.rows) == 0 {
		title, advice := f.emptyMessage()
		c.TextTruncated(2, min(1, h-1), w-4, title, base)
		for i, line := range wrapWords(advice, w-4) {
			c.TextTruncated(2, 3+i, w-4, line, muted)
		}
		return
	}
	f.clampScroll(h)
	bar := draw.Scrollbar{Total: len(f.rows), Visible: h, Offset: f.offset}
	rowW := w
	if bar.Needed() {
		rowW--
	}
	rows := c.Sub(draw.Rect{W: rowW, H: h})
	c.OnMouse(draw.Rect{W: rowW, H: h}, f.listMouse)
	for y := 0; y < h && f.offset+y < len(f.rows); y++ {
		f.drawRow(rows, y, f.offset+y, base)
	}
	if bar.Needed() {
		bar.Draw(c, draw.Rect{X: rowW, W: 1, H: h}, func(offset int) { f.offset = offset })
	}
}

func wrapWords(text string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" && draw.TextWidth(line)+1+draw.TextWidth(word) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

func (f *finder) listMouse(e draw.MouseEvent) {
	switch e.Action {
	case draw.MouseWheel:
		f.offset = max(0, min(f.offset+3*e.WheelY, len(f.rows)-f.listH))
	case draw.MousePress:
		index := f.offset + e.Y
		if e.Button != draw.ButtonLeft || index < 0 || index >= len(f.rows) || !f.rows[index].selectable() {
			return
		}
		if index != f.selected {
			f.preview.scroll = 0
		}
		f.selected = index
		if e.Clicks >= 2 {
			f.accept(true)
		}
	}
}

func rowIcon(kind finderRowKind) (icons.Name, bool) {
	switch kind {
	case findNote:
		return icons.Markdown, true
	case findTag:
		return icons.Tag, true
	case findHeading:
		return icons.Outline, true
	case findCreate:
		return icons.Write, true
	}
	return 0, false
}

func (f *finder) drawRow(c draw.Canvas, y, index int, base draw.Style) {
	row, w := f.rows[index], c.Width()
	st := base
	if index == f.selected {
		st = c.Style(theme.PickerItemSelected)
		c.Fill(draw.Rect{Y: y, W: w, H: 1}, st)
	}
	muted := st.Without(draw.Bold)
	if fg := c.Style(theme.TextMuted).FG; fg.Set && index != f.selected {
		muted.FG = fg
	}
	match := c.Style(theme.PickerMatch).Over(st)
	x, right := 1, w-1
	switch row.kind {
	case findSection:
		c.TextTruncated(x, y, right-x, strings.ToUpper(row.label), muted.With(draw.Bold))
		return
	case findMore:
		c.TextTruncated(x+finderGutter+2, y, right-x-finderGutter-2, row.label, muted)
		return
	case findNotice:
		c.TextTruncated(x, y, right-x, row.label, muted)
		return
	case findHit:
		number := fmt.Sprintf("%*d", finderGutter, row.line+1)
		c.Text(x, y, number, muted)
		x += finderGutter + 2
		text, ranges := excerpt(row.label, row.ranges, right-x, c.Icon(ellipsis))
		drawRanges(c, x, y, right-x, text, ranges, st, match.With(draw.Bold))
		return
	}
	if icon, ok := rowIcon(row.kind); ok {
		x += c.Text(x, y, c.Icon(icon)+" ", st)
	}
	if hintW := draw.TextWidth(row.hint); hintW > 0 && right-hintW-2-x >= 8 {
		c.Text(right-hintW, y, row.hint, muted)
		right -= hintW + 2
	}
	label := st
	if row.kind == findNote || row.kind == findCreate {
		label = st.With(draw.Bold)
	}
	x += drawRanges(c, x, y, right-x, row.label, row.ranges, label, match.With(draw.Bold))
	if row.detail != "" && right-x >= 6 {
		c.TextTruncated(x+2, y, right-x-2, row.detail, muted)
	}
}

func (f *finder) drawPreview(c draw.Canvas) {
	w, h := c.Size()
	surface := c.Style(theme.EditorBG)
	text := c.StyleOn(theme.Text, theme.EditorBG)
	muted := c.StyleOn(theme.TextMuted, theme.EditorBG)
	c.Fill(c.Bounds(), surface)
	c.OnMouse(c.Bounds(), func(e draw.MouseEvent) {
		if e.Action == draw.MouseWheel {
			f.preview.scroll += 3 * e.WheelY
		}
	})
	row, ok := f.selectedRow()
	switch {
	case !ok:
		c.TextTruncated(2, 1, w-4, "Nothing to preview", muted)
	case row.kind == findTag:
		f.drawTagPreview(c, row, text, muted)
	case row.kind == findCreate:
		c.TextTruncated(2, 1, w-4, "A new note will be created at", muted)
		c.TextTruncated(2, 2, w-4, f.p.h.RelPath(row.path), text.With(draw.Bold))
	default:
		f.drawNotePreview(c, row, h)
	}
}

func (f *finder) drawTagPreview(c draw.Canvas, row finderRow, text, muted draw.Style) {
	w, h := c.Size()
	notes := f.taggedNotes(row.tag)
	c.TextTruncated(2, 1, w-4, plural(len(notes), "note")+" tagged #"+row.tag, muted)
	for i, note := range notes {
		y := 3 + i
		if y >= h {
			break
		}
		x := 2 + c.Text(2, y, c.Icon(icons.Markdown)+" ", text)
		x += c.TextTruncated(x, y, w-x-2, note.Title, text)
		if where := f.p.relNoExt(note.Path); where != note.Title {
			c.TextTruncated(x+2, y, w-x-4, where, muted)
		}
	}
}

type taggedCache struct {
	tag        string
	generation int
	valid      bool
	notes      []vault.NoteInfo
}

func (f *finder) taggedNotes(tag string) []vault.NoteInfo {
	t := &f.tagged
	if !t.valid || t.tag != tag || t.generation != f.p.sync.generation {
		*t = taggedCache{tag: tag, generation: f.p.sync.generation, valid: true, notes: f.p.h.Vault().NotesWithTag(tag)}
	}
	return t.notes
}

func (f *finder) previewText(file string) []string {
	pv := &f.preview
	if pv.path != file || pv.generation != f.p.sync.generation || pv.lines == nil {
		content, _ := f.p.h.Vault().Text(file)
		pv.path, pv.generation = file, f.p.sync.generation
		pv.lines = strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
		pv.tokensFor = ""
	}
	return pv.lines
}

func (f *finder) previewTokens(lines []string, top, height int) []tokenLine {
	pv := &f.preview
	key := fmt.Sprintf("%s:%d:%d:%d", pv.path, pv.generation, top, height)
	if pv.tokensFor != key {
		pv.tokens = tokenize(lines, top, top+height-1)
		pv.tokensFor, pv.tokensTop = key, top
	}
	return pv.tokens
}

func (f *finder) hitRanges(file string) map[int][]textRange {
	out := map[int][]textRange{}
	for _, row := range f.rows {
		if row.kind == findHit && row.path == file {
			out[row.line] = row.ranges
		}
	}
	return out
}

func (f *finder) drawNotePreview(c draw.Canvas, row finderRow, h int) {
	w := c.Width()
	lines := f.previewText(row.path)
	pv := &f.preview
	maxTop := max(0, len(lines)-h)
	anchor := max(0, min(row.line-h/3, maxTop))
	pv.scroll = max(-anchor, min(pv.scroll, maxTop-anchor))
	top := anchor + pv.scroll
	tokens := f.previewTokens(lines, top, h)
	hits := f.hitRanges(row.path)
	th := c.Theme()
	base := c.StyleOn(theme.Text, theme.EditorBG)
	number := c.StyleOn(theme.LineNumber, theme.EditorBG)
	current := c.Style(theme.CurrentLine)
	found := c.Style(theme.FindMatch)
	foundActive := c.Style(theme.FindMatchActive)
	textX := finderGutter + 2
	tab := max(1, f.p.h.Settings().Editor.TabWidth)
	skip := 0
	for lineNo := top; lineNo < min(top+h, len(lines)); lineNo++ {
		if len(hits[lineNo]) > 0 && (skip == 0 || lineNo == row.line) {
			skip = previewSkip(lines[lineNo], hits[lineNo], w-textX-1, tab)
		}
	}
	for y := 0; y < h && top+y < len(lines); y++ {
		lineNo := top + y
		lineBase, numberStyle, match := base, number, found
		focusLine := lineNo == row.line && row.kind != findNote
		if focusLine {
			lineBase = base.WithBG(current.BG)
			numberStyle = c.StyleOn(theme.LineNumberActive, theme.EditorBG).WithBG(current.BG)
			match = foundActive
			c.Fill(draw.Rect{Y: y, W: w, H: 1}, lineBase)
		}
		c.Text(0, y, fmt.Sprintf("%*d ", finderGutter, lineNo+1), numberStyle)
		ranges := hits[lineNo]
		if y < len(tokens) {
			drawSourceLine(c, textX, y, w-textX-1, skip, tab, lines[lineNo], tokens[y], ranges, th, lineBase, match)
		}
	}
	bar := draw.Scrollbar{Total: len(lines), Visible: h, Offset: top}
	bar.Draw(c, draw.Rect{X: w - 1, W: 1, H: h}, func(offset int) { pv.scroll = offset - anchor })
}

func spanAt(spans []markdown.Span, offset int, from int) (markdown.Span, int, bool) {
	for from < len(spans) && spans[from].End <= offset {
		from++
	}
	if from < len(spans) && spans[from].Start <= offset {
		return spans[from], from, true
	}
	return markdown.Span{}, from, false
}

func previewSkip(raw string, ranges []textRange, width, tab int) int {
	if len(ranges) == 0 || width <= 0 {
		return 0
	}
	before := buffer.LineWidth(raw[:min(ranges[0].start, len(raw))], tab)
	if before <= width*2/3 {
		return 0
	}
	return before - width/3
}

func drawSourceLine(c draw.Canvas, x, y, width, skip, tab int, raw string, token tokenLine, ranges []textRange, th *theme.Theme, base, match draw.Style) {
	if width <= 0 {
		return
	}
	plain := editor.SpanStyle(th, markdown.Span{}, token.info, base)
	more := c.Icon(ellipsis)
	first, limit := skip, skip+width
	if skip > 0 && raw != "" {
		c.TextMax(x, y, 1, more, base)
		first++
	}
	overflow := buffer.LineWidth(raw, tab) > limit
	if overflow {
		limit--
		c.TextMax(x+width-1, y, 1, more, base)
	}
	cell, next := 0, 0
	buffer.EachCluster(raw, func(start, end, cw int) bool {
		cluster := raw[start:end]
		if cluster == "\t" {
			cw = buffer.TabWidthAt(cell, tab)
			cluster = strings.Repeat(" ", cw)
		}
		at := cell
		cell += cw
		if at < first {
			return true
		}
		if at+cw > limit {
			return false
		}
		st := plain
		if span, idx, ok := spanAt(token.spans, start, next); ok {
			st, next = editor.SpanStyle(th, span, token.info, base), idx
		} else {
			next = idx
		}
		if inRanges(ranges, start) {
			st = match.Over(st)
		}
		c.TextMax(x+at-skip, y, cw, cluster, st)
		return true
	})
}
