package diffview

import (
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
)

type palette struct {
	base, num, sign        draw.Style
	del, ins, fill, foldSt draw.Style
	delWord, insWord       draw.Style
	header, headerMuted    draw.Style
}

func styles(c draw.Canvas, prose bool) palette {
	base := c.Style(theme.EditorBG)
	text := c.StyleOn(theme.Text, theme.EditorBG)
	bg := base.BG
	delFG := c.Style(theme.CodeDeleted).FG
	insFG := c.Style(theme.CodeInserted).FG
	p := palette{
		base:   text,
		num:    c.StyleOn(theme.LineNumber, theme.EditorBG),
		sign:   c.StyleOn(theme.TextMuted, theme.EditorBG),
		fill:   c.StyleOn(theme.TextMuted, theme.EditorBG).With(draw.Faint),
		foldSt: c.StyleOn(theme.TextMuted, theme.EditorBG).With(draw.Italic),
		header: c.StyleOn(theme.DialogTitle, theme.Dialog).With(draw.Bold),
	}
	p.headerMuted = c.StyleOn(theme.TextMuted, theme.Dialog)
	if c.Monochrome() || !bg.Set {
		p.del = text.With(draw.Strike)
		p.ins = text.With(draw.Bold)
		p.delWord = p.del.With(draw.Reverse)
		p.insWord = p.ins.With(draw.Reverse)
		return p
	}
	p.del = text.WithBG(bg.Mix(delFG, 0.18))
	p.ins = text.WithBG(bg.Mix(insFG, 0.18))
	p.delWord = text.WithBG(bg.Mix(delFG, 0.42))
	p.insWord = text.WithBG(bg.Mix(insFG, 0.42))
	if prose {
		p.delWord = text.WithBG(bg.Mix(delFG, 0.55)).With(draw.Strike)
		p.insWord = text.WithBG(bg.Mix(insFG, 0.55)).With(draw.Bold)
	}
	return p
}

func (v *View) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	pal := styles(c, v.o.Prose)
	c.Clear(pal.base)
	if w < 4 || h < 2 {
		return
	}
	v.width = w
	plan := v.planHeader(w)
	if h <= plan.rows() {
		plan.keys = ""
	}
	v.height = h - plan.rows()
	v.rebuild()
	if v.pending >= 0 && v.built {
		v.scrollTo(v.rowForLine(v.pending) - v.height/3)
		v.pending = -1
	}
	if v.reveal && v.built {
		v.revealChange()
		v.reveal = false
	}
	v.scrollTo(v.top)
	v.syncChange()
	plan = v.planHeader(w)
	if v.height+plan.rows() > h {
		plan.keys = ""
	}
	v.drawHeader(c.Sub(draw.Rect{W: w, H: h - v.height}), plan, pal)
	body := c.Sub(draw.Rect{Y: h - v.height, W: w, H: v.height})
	switch {
	case v.notice != "":
		body.TextCentered(draw.Rect{W: w, H: v.height}, v.notice, pal.sign)
		return
	case v.o.Binary:
		body.TextCentered(draw.Rect{W: w, H: v.height}, "Binary file "+c.Icon(icons.Dash)+" no text diff", pal.sign)
		return
	case v.m == nil || !v.o.Plain && len(v.m.hunks) == 0:
		body.TextCentered(draw.Rect{W: w, H: v.height}, capitalize(v.emptyText()), pal.sign)
		return
	}
	bar := draw.Scrollbar{Total: len(v.rows), Visible: v.height, Offset: v.top, WheelStep: wheelStep}
	width := w
	if bar.Needed() {
		width--
	}
	digits := v.digits()
	for y := 0; y < v.height && v.top+y < len(v.rows); y++ {
		r := v.rows[v.top+y]
		if v.side {
			v.drawSide(body, y, width, digits, r, pal)
		} else {
			v.drawInline(body, y, width, digits, r, pal)
		}
	}
	if bar.Needed() {
		bar.Draw(body, draw.Rect{X: width, W: 1, H: v.height}, v.scrollTo)
	}
	body.OnMouse(draw.Rect{W: width, H: v.height}, v.mouse)
}

type hint struct {
	text string
	rank int
}

func (v *View) diffing() bool { return !v.o.Plain && !v.o.Binary && v.m != nil }

func (v *View) onlySpaceHidden() bool {
	return v.diffing() && v.o.IgnoreSpace && v.ChangeCount() == 0 && !slices.Equal(v.o.Old, v.o.New)
}

func (v *View) emptyText() string {
	switch {
	case v.onlySpaceHidden():
		return onlySpaceText
	case v.o.Empty != "":
		return v.o.Empty
	}
	return "no changes"
}

const onlySpaceText = "no changes except whitespace · w shows them"

type hintStyle int

const (
	fullHints hintStyle = iota
	shortHints
	compactHints
)

func (v *View) hints(style hintStyle) []hint {
	if v.notice != "" {
		return []hint{{v.stepHint(), 0}, {"Esc close", 1}}
	}
	var out []hint
	if v.flash != "" {
		out = append(out, hint{v.flash, 0})
	}
	if v.atEnd {
		out = append(out, hint{endOfReview, 0})
	}
	spaceOnly := false
	switch n := v.ChangeCount(); {
	case n > 0:
		spaceOnly = v.SpaceOnly(max(v.change, 0))
		if style == compactHints {
			out = append(out, hint{strconv.Itoa(max(v.change, 0)+1) + " of " + strconv.Itoa(n), 0}, hint{"n/p", 2})
			break
		}
		status := "change " + strconv.Itoa(max(v.change, 0)+1) + " of " + strconv.Itoa(n)
		if spaceOnly {
			status += " (whitespace only)"
		}
		if origin := v.m.origin(max(v.change, 0)); origin != "" {
			status += hintSep + origin
		}
		out = append(out, hint{status, 0}, hint{"n/p next/prev", 2})
	case v.diffing():
		out = append(out, hint{v.emptyText(), 0})
	}
	if v.o.Detail != "" {
		out = append(out, hint{v.o.Detail, 2})
	}
	if v.o.OnStep != nil {
		out = append(out, hint{v.stepHint(), 3})
	}
	if v.diffing() && (v.sideActive() || v.width >= minSideWidth) {
		mode := "side by side"
		if v.sideActive() {
			mode = "inline"
		}
		out = append(out, hint{"t " + mode, 4})
	}
	if v.o.OnOpenLine != nil {
		out = append(out, hint{"g go to line", 4})
	}
	for _, a := range v.o.Actions {
		switch {
		case a.Label != "" && a.Minor:
			out = append(out, hint{a.Key + " " + a.Label, 5})
		case a.Label != "":
			out = append(out, hint{actionHint(a, style), 3})
		}
	}
	if v.o.OnOpenTab != nil {
		out = append(out, hint{"o open as tab", 6})
	}
	if v.o.OnCopy != nil && v.o.Path != "" {
		out = append(out, hint{"y copy location", 7})
	}
	if v.diffing() && !v.onlySpaceHidden() {
		switch {
		case spaceOnly:
			out = append(out, hint{"w ignore whitespace", 1})
		case v.o.IgnoreSpace:
			out = append(out, hint{"w show whitespace", 3})
		case !v.o.Prose:
			out = append(out, hint{"w ignore whitespace", 3})
		}
	}
	if style == compactHints {
		return append(out, hint{"Esc", 1})
	}
	return append(out, hint{"Esc close", 1})
}

func actionHint(a Action, style hintStyle) string {
	label := a.Label
	if style != fullHints {
		label = label[strings.LastIndex(label, " ")+1:]
	}
	return a.Key + " " + label
}

type headerPlan struct {
	title string
	right string
	keys  string
}

func (p headerPlan) rows() int {
	if p.keys != "" {
		return 2
	}
	return 1
}

func (v *View) planHeader(w int) headerPlan {
	name, folder := splitTitle(v.o.Title)
	labels := ""
	if v.o.Before != "" || v.o.After != "" {
		labels = hintSep + v.o.Before + " → " + v.o.After
	}
	full := name + labels
	if folder != "" {
		full += hintSep + folder
	}
	floor := max(draw.TextWidth(name), min(draw.TextWidth(full), max(titleFloor, draw.TextWidth(name+labels))))
	for _, style := range []hintStyle{fullHints, shortHints} {
		hints := v.hints(style)
		right := fitHints(hints, w-floor-headerPadding, hintSep)
		if v.complete(right, style) && (v.o.Detail == "" || strings.Contains(right, v.o.Detail)) {
			room := max(0, w-draw.TextWidth(right)-headerPadding)
			left := slices.DeleteFunc(hints, func(h hint) bool { return strings.Contains(right, h.text) })
			return headerPlan{title: fitTitle(name, labels, folder, room), right: right, keys: fitHints(left, w-2, hintSep)}
		}
	}
	plan := headerPlan{right: v.o.Detail}
	if draw.TextWidth(plan.right) > w-draw.TextWidth(name)-headerPadding {
		plan.right = ""
	}
	plan.title = fitTitle(name, labels, folder, max(0, w-draw.TextWidth(plan.right)-headerPadding))
	var keys []hint
	for _, style := range []hintStyle{fullHints, shortHints, compactHints} {
		keys = slices.DeleteFunc(v.hints(style), func(h hint) bool { return v.o.Detail != "" && h.text == v.o.Detail })
		if plan.keys = fitHints(keys, w-2, hintSep); v.complete(plan.keys, style) {
			break
		}
	}
	if plan.keys == "" {
		plan.keys = " "
	}
	return plan
}

func (v *View) complete(text string, style hintStyle) bool {
	return v.shownActions(text, style) == v.coreActions() && (v.ChangeCount() == 0 || strings.Contains(text, "n/p"))
}

func (v *View) coreActions() int {
	n := 0
	for _, a := range v.o.Actions {
		if a.Label != "" && !a.Minor {
			n++
		}
	}
	return n
}

func (v *View) shownActions(header string, style hintStyle) int {
	n := 0
	for _, a := range v.o.Actions {
		if a.Label != "" && !a.Minor && strings.Contains(header, actionHint(a, style)) {
			n++
		}
	}
	return n
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (v *View) stepHint() string {
	text := "]/[ next/prev file"
	if v.o.Position != "" {
		text += " (" + v.o.Position + ")"
	}
	return text
}

func fitHints(hints []hint, budget int, sep string) string {
	keep := make([]bool, len(hints))
	sepW := draw.TextWidth(sep)
	used := 0
	for rank := 0; rank <= 7; rank++ {
		if !keepHintsOfRank(hints, rank, budget, sepW, keep, &used) {
			return ""
		}
	}
	return joinKeptHints(hints, keep, sep)
}

func keepHintsOfRank(hints []hint, rank, budget, sepW int, keep []bool, used *int) bool {
	for i, h := range hints {
		if h.rank != rank {
			continue
		}
		need := draw.TextWidth(h.text)
		if *used > 0 {
			need += sepW
		}
		if *used+need > budget {
			if rank == 0 {
				return false
			}
			continue
		}
		keep[i] = true
		*used += need
	}
	return true
}

func joinKeptHints(hints []hint, keep []bool, sep string) string {
	text := ""
	for i, h := range hints {
		if !keep[i] {
			continue
		}
		if text != "" {
			text += sep
		}
		text += h.text
	}
	return text
}

const (
	hintSep       = " · "
	titleFloor    = 24
	titleMinRoom  = 8
	headerPadding = 4
)

func (v *View) drawHeader(c draw.Canvas, plan headerPlan, pal palette) {
	w := c.Width()
	c.Clear(c.Style(theme.Dialog))
	room := max(0, w-draw.TextWidth(plan.right)-headerPadding)
	c.TextTruncated(1, 0, room, plan.title, pal.header)
	if plan.right != "" {
		c.TextRight(w-1, 0, plan.right, pal.headerMuted)
	}
	if plan.keys != "" {
		c.TextRight(w-1, 1, strings.TrimSpace(plan.keys), pal.headerMuted)
	}
}

func splitTitle(title string) (name, folder string) {
	i := strings.LastIndex(title, "/")
	if i < 0 || i == len(title)-1 {
		return title, ""
	}
	return title[i+1:], title[:i]
}

func fitTitle(name, labels, folder string, room int) string {
	text := name + labels
	if folder == "" {
		if draw.TextWidth(text) <= room {
			return text
		}
		return name
	}
	if keep := room - draw.TextWidth(text+hintSep); keep >= titleMinRoom {
		return text + hintSep + TruncateLeft(folder, keep)
	}
	if draw.TextWidth(text) <= room {
		return text
	}
	return name
}

func (v *View) rowStyle(k kind, pal palette) (line, word draw.Style, sign string) {
	switch k {
	case deleted:
		return pal.del, pal.delWord, "-"
	case inserted:
		return pal.ins, pal.insWord, "+"
	}
	return pal.base, pal.base, " "
}

func (v *View) drawInline(c draw.Canvas, y, width, digits int, r row, pal palette) {
	if r.kind == fold {
		v.drawFold(c, 0, y, width, r, pal)
		return
	}
	line, word, sign := v.rowStyle(r.kind, pal)
	c.Fill(draw.Rect{Y: y, W: width, H: 1}, line)
	x := 0
	num := pal.num.WithBG(line.BG)
	if !v.o.Plain {
		if r.oldNo > 0 {
			c.TextRight(x+digits, y, strconv.Itoa(r.oldNo), num)
		}
		x += digits + 1
	}
	if r.newNo > 0 {
		c.TextRight(x+digits, y, strconv.Itoa(r.newNo), num)
	}
	x += digits + 1
	if !v.o.Plain {
		if !r.cont {
			c.Text(x, y, sign, pal.sign.WithBG(line.BG))
		}
		x += 2
	}
	code := codeAt(v.curCode, r.newNo)
	if r.kind == deleted {
		code = codeAt(v.oldCode, r.oldNo)
	}
	v.drawText(c, x, y, width-x, textRun{
		text: r.text, from: r.from, to: r.to,
		spans: r.spans, code: code, line: line, word: word,
	})
}

func (v *View) drawSide(c draw.Canvas, y, width, digits int, r row, pal palette) {
	half := (width - 1) / 2
	if r.kind == fold {
		v.drawFold(c, 0, y, width, r, pal)
		return
	}
	v.drawCell(c, 0, y, half, digits, r.left, pal)
	c.Text(half, y, c.Icon(icons.Splitter), pal.sign)
	v.drawCell(c, half+1, y, width-half-1, digits, r.right, pal)
}

func (v *View) drawCell(c draw.Canvas, x, y, width, digits int, cl cell, pal palette) {
	if cl.kind == filler {
		c.FillWith(draw.Rect{X: x, Y: y, W: width, H: 1}, " ", pal.fill)
		return
	}
	line, word, _ := v.rowStyle(cl.kind, pal)
	c.Fill(draw.Rect{X: x, Y: y, W: width, H: 1}, line)
	if cl.no > 0 {
		c.TextRight(x+digits, y, strconv.Itoa(cl.no), pal.num.WithBG(line.BG))
	}
	off := digits + 1
	code := codeAt(v.curCode, cl.no)
	if cl.kind == deleted {
		code = codeAt(v.oldCode, cl.no)
	}
	v.drawText(c, x+off, y, width-off, textRun{
		text: cl.text, from: cl.from, to: cl.to,
		spans: cl.spans, code: code, line: line, word: word,
	})
}

func (v *View) drawFold(c draw.Canvas, x, y, width int, r row, pal palette) {
	c.Fill(draw.Rect{X: x, Y: y, W: width, H: 1}, pal.base)
	label := c.Icon(icons.Ellipsis) + " " + strconv.Itoa(r.folded) + " unchanged lines (Enter or click to show)"
	c.TextTruncated(x+2, y, width-3, label, pal.foldSt)
}

type textRun struct {
	text       string
	from, to   int
	spans      []gitstate.Span
	code       []markdown.Span
	line, word draw.Style
}

func (v *View) drawText(c draw.Canvas, x, y, width int, run textRun) {
	if width <= 0 {
		return
	}
	text, xoff := run.text, v.xoff
	if run.to > 0 {
		text, xoff = text[run.from:run.to], 0
	}
	for _, p := range layoutText(text, xoff, width) {
		at := run.from + p.start
		st := run.line
		if inSpans(run.spans, at) {
			st = run.word
		}
		if fg, ok := codeColor(c, run.code, at); ok {
			st = st.WithFG(fg)
		}
		c.Set(x+p.col, y, p.text, p.width, st)
	}
}

func codeColor(c draw.Canvas, code []markdown.Span, at int) (draw.Color, bool) {
	if c.Monochrome() {
		return draw.Color{}, false
	}
	for _, s := range code {
		if at >= s.Start && at < s.End {
			role, ok := markdown.CodeRole(s.Kind)
			if !ok {
				return draw.Color{}, false
			}
			fg := c.Style(role).FG
			return fg, fg.Set
		}
	}
	return draw.Color{}, false
}

func (v *View) mouse(e draw.MouseEvent) {
	switch e.Action {
	case draw.MouseWheel:
		if e.WheelX != 0 || e.Shift {
			dx := e.WheelX
			if dx == 0 {
				dx = e.WheelY
			}
			v.xoff = max(0, v.xoff+dx*hScrollStep)
			return
		}
		v.scrollTo(v.top + wheelStep*e.WheelY)
	case draw.MousePress:
		if e.Button == draw.ButtonLeft {
			v.expandFold(v.top + e.Y)
		}
	}
}
