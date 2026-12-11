package diffview

import (
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type Options struct {
	Title       string
	Old, New    []string
	Language    string
	Plain       bool
	Binary      bool
	Line        int
	SideBySide  bool
	IgnoreSpace bool
	Position    string
	OnLayout    func(sideBySide bool)
	OnSpace     func(ignore bool)
	OnOpenTab   func()
	OnStep      func(delta int)
	OnOpenLine  func(line int)
	Prose       bool
	Before      string
	After       string
	Start       int
	Actions     []Action
	Path        string
	OnCopy      func(ref string)
	Empty       string
	Detail      string
	Base        []string
	AtEnd       bool
}

type Action struct {
	Key   string
	Label string
	Minor bool
	Run   func(c Change)
}

type Change struct {
	Index            int
	OldStart, OldEnd int
	NewStart, NewEnd int
}

const (
	minSideWidth = 100
	hScrollStep  = 8
	wheelStep    = 3
)

type View struct {
	o        Options
	m        *model
	rows     []row
	firsts   []int
	side     bool
	built    bool
	builtFor bool
	builtW   int
	moved    bool
	top      int
	xoff     int
	change   int
	height   int
	width    int
	pending  int
	reveal   bool
	oldCode  [][]markdown.Span
	curCode  [][]markdown.Span
	notice   string
	flash    string
	queued   []plugin.KeyEvent
	atEnd    bool
}

func New(o Options) *View {
	v := &View{o: o, change: -1, pending: -1}
	if o.Binary {
		return v
	}
	v.m = newModel(o.Old, o.New, o.Plain, o.IgnoreSpace)
	v.m.origins = origins(o.Base, o.Old, o.New, v.m.hunks)
	if o.Language != "" && sourceLanguage(o.Language) {
		v.oldCode, v.curCode = highlight(o.Language, o.Old), highlight(o.Language, o.New)
	}
	switch {
	case o.Line < 0 && len(v.m.hunks) > 0:
		v.change = min(max(o.Start, 0), len(v.m.hunks)-1)
		v.reveal = true
	case o.Line >= 0:
		v.pending = o.Line
	}
	return v
}

func (v *View) Replace(o Options) {
	queued, atEnd := v.queued, v.atEnd && o.AtEnd && o.Title == v.o.Title
	next := New(o)
	next.width, next.height, next.atEnd = v.width, v.height, atEnd
	*v = *next
	if len(queued) > 0 {
		v.rebuild()
	}
	for _, e := range queued {
		v.HandleKey(e)
	}
}

func (v *View) Placeholder(title, position, text string, atEnd bool) {
	v.o.Title, v.o.Position, v.o.AtEnd, v.notice, v.queued = title, position, atEnd, text, nil
	v.m, v.rows, v.firsts, v.built = nil, nil, nil, false
	v.top, v.xoff, v.change, v.pending, v.reveal, v.moved = 0, 0, -1, -1, false, false
}

func (v *View) stepFile(e plugin.KeyEvent) bool {
	if v.o.OnStep == nil {
		return false
	}
	delta := 1
	if e.Key == "[" {
		delta = -1
	}
	if delta > 0 && v.o.AtEnd && !v.atEnd {
		v.atEnd = true
		return true
	}
	v.atEnd = false
	v.o.OnStep(delta)
	return true
}

const endOfReview = "End of review · ] starts over"

func (v *View) holdKey(e plugin.KeyEvent) bool {
	switch {
	case e.Key == "]" || e.Key == "[":
		return v.stepFile(e)
	case e.Key == "esc" || strings.HasPrefix(e.Key, "ctrl+"):
		return false
	case len(v.queued) < 8:
		v.queued = append(v.queued, e)
	}
	return true
}

func sourceLanguage(lang string) bool {
	switch lang {
	case markdown.LanguageMarkdown, markdown.LanguageText:
		return false
	}
	return true
}

func highlight(lang string, lines []string) [][]markdown.Span {
	if len(lines) == 0 || len(lines) > 5000 {
		return nil
	}
	c := markdown.NewCache(markdown.Lines(lines))
	c.SetLanguage(lang)
	c.Prepare(len(lines) - 1)
	out := make([][]markdown.Span, len(lines))
	for i := range lines {
		out[i] = c.Line(i)
	}
	return out
}

func codeAt(code [][]markdown.Span, no int) []markdown.Span {
	if no <= 0 || no > len(code) {
		return nil
	}
	return code[no-1]
}

func (v *View) ChangeCount() int {
	if v.m == nil {
		return 0
	}
	return len(v.m.hunks)
}

func (v *View) sideActive() bool { return v.o.SideBySide && !v.o.Plain && v.width >= minSideWidth }

func (v *View) rebuild() {
	if v.m == nil {
		return
	}
	side := v.sideActive()
	if v.built && v.builtFor == side && (!v.o.Prose || v.builtW == v.width) {
		return
	}
	anchor := v.anchorLine()
	onFold := v.built && v.top < len(v.rows) && v.rows[v.top].kind == fold
	v.builtW = v.width
	v.rows = v.layoutRows(side)
	v.firsts = hunkRows(v.rows, len(v.m.hunks))
	v.built, v.builtFor, v.side = true, side, side
	if anchor >= 0 {
		v.top = v.rowForLine(anchor)
		if onFold && v.top > 0 && v.rows[v.top-1].kind == fold {
			v.top--
		}
	}
}

func (v *View) digits() int {
	return len(strconv.Itoa(max(len(v.o.Old), len(v.o.New), 1)))
}

func (v *View) gutter() int {
	if v.o.Plain {
		return v.digits() + 1
	}
	return 2*(v.digits()+1) + 2
}

func (v *View) layoutRows(side bool) []row {
	rows := v.m.rows(side)
	if !v.o.Prose || v.width <= 0 {
		return rows
	}
	width := v.width - 1
	half := (width - 1) / 2
	cell := v.digits() + 1
	return wrapRows(rows, side, width-v.gutter(), half-cell, width-half-1-cell)
}

func (v *View) anchorLine() int {
	if !v.built || v.top >= len(v.rows) {
		return -1
	}
	for i := v.top; i < len(v.rows); i++ {
		if n := v.rows[i].newNo; n > 0 {
			return n - 1
		}
	}
	return -1
}

func (v *View) rowForLine(line int) int {
	best := 0
	for i, r := range v.rows {
		if r.newNo > 0 && r.newNo-1 <= line {
			best = i
		}
		if r.newNo-1 == line && r.kind != deleted {
			return i
		}
	}
	return best
}

func (v *View) maxTop() int { return max(0, len(v.rows)-v.height) }

func (v *View) scrollTo(top int) { v.top = min(max(0, top), v.maxTop()) }

func (v *View) revealChange() {
	if v.change < 0 || v.change >= len(v.firsts) || v.firsts[v.change] < 0 {
		return
	}
	row := v.firsts[v.change]
	if row < v.top || row >= v.top+v.height {
		v.scrollTo(row - v.height/3)
	}
}

func (v *View) syncChange() {
	if len(v.firsts) == 0 {
		return
	}
	if v.change >= 0 && v.firsts[v.change] >= v.top && v.firsts[v.change] < v.top+v.height {
		return
	}
	pick := -1
	for i, row := range v.firsts {
		if row < 0 {
			continue
		}
		if row >= v.top {
			if row < v.top+v.height || pick < 0 {
				pick = i
			}
			break
		}
		pick = i
	}
	if pick >= 0 {
		v.change = pick
	}
}

func (v *View) move(forward bool) {
	if v.ChangeCount() == 0 {
		return
	}
	v.change = step(v.change, v.ChangeCount(), forward)
	v.moved = true
	row := v.firsts[v.change]
	if row >= 0 {
		v.scrollTo(row - v.height/3)
	}
}

func (v *View) toggleLayout() {
	if v.o.Plain {
		return
	}
	if !v.sideActive() && v.width > 0 && v.width < minSideWidth {
		v.flash = "too narrow for side by side (needs " + strconv.Itoa(minSideWidth) + " columns)"
		return
	}
	v.o.SideBySide = !v.o.SideBySide
	if v.o.OnLayout != nil {
		v.o.OnLayout(v.o.SideBySide)
	}
}

func (v *View) toggleSpace() {
	if v.o.Plain || v.m == nil {
		return
	}
	anchor := v.anchorLine()
	v.o.IgnoreSpace = !v.o.IgnoreSpace
	v.m = newModel(v.o.Old, v.o.New, false, v.o.IgnoreSpace)
	v.m.origins = origins(v.o.Base, v.o.Old, v.o.New, v.m.hunks)
	v.built, v.change = false, -1
	v.rebuild()
	if anchor >= 0 {
		v.top = v.rowForLine(anchor)
	}
	if v.o.OnSpace != nil {
		v.o.OnSpace(v.o.IgnoreSpace)
	}
}

func (v *View) currentLine() int {
	if v.change >= 0 && v.change < len(v.firsts) && v.firsts[v.change] >= 0 {
		for i := v.firsts[v.change]; i < len(v.rows); i++ {
			if r := v.rows[i]; r.newNo > 0 && r.right.kind != filler {
				return r.newNo - 1
			}
			if r := v.rows[i]; r.hunk != v.change {
				break
			}
		}
		return max(v.m.hunks[v.change].NewStart, 0)
	}
	return max(v.anchorLine(), 0)
}

func (v *View) SpaceOnly(change int) bool {
	return v.m != nil && change >= 0 && change < len(v.m.spaceOnly) && v.m.spaceOnly[change]
}

func (v *View) expandFold(index int) bool {
	if index < 0 || index >= len(v.rows) || v.rows[index].kind != fold {
		return false
	}
	v.m.expanded[v.rows[index].fold] = true
	v.rows = v.layoutRows(v.side)
	v.firsts = hunkRows(v.rows, len(v.m.hunks))
	return true
}

func (v *View) changeRow() int {
	if v.change >= 0 && v.change < len(v.firsts) {
		return v.firsts[v.change]
	}
	return -1
}

func (v *View) expandNearest() {
	anchor := v.changeRow()
	if anchor < v.top || anchor >= v.top+v.height {
		anchor = v.top
	}
	best := -1
	for i := v.top; i < min(len(v.rows), v.top+v.height); i++ {
		if v.rows[i].kind == fold && (best < 0 || abs(i-anchor) < abs(best-anchor)) {
			best = i
		}
	}
	before := v.changeRow()
	visible := before >= v.top && before < v.top+v.height
	if !v.expandFold(best) {
		return
	}
	if after := v.changeRow(); visible && after >= 0 {
		v.scrollTo(v.top + after - before)
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (v *View) Current() Change {
	if v.m == nil || v.change < 0 || v.change >= len(v.m.hunks) {
		return Change{Index: -1}
	}
	h := v.m.hunks[v.change]
	return Change{Index: v.change, OldStart: h.OldStart, OldEnd: h.OldStart + h.OldCount, NewStart: h.NewStart, NewEnd: h.NewStart + h.NewCount}
}

func (v *View) HandleKey(e plugin.KeyEvent) bool {
	if v.notice != "" {
		return v.holdKey(e)
	}
	v.flash = ""
	for _, a := range v.o.Actions {
		if a.Key == e.Key && a.Run != nil {
			v.rebuild()
			a.Run(v.Current())
			return true
		}
	}
	page := max(1, v.height-1)
	switch e.Key {
	case "o":
		if v.o.OnOpenTab == nil {
			return false
		}
		v.o.OnOpenTab()
	case "up":
		v.scrollTo(v.top - 1)
	case "down":
		v.scrollTo(v.top + 1)
	case "pgup":
		v.scrollTo(v.top - page)
	case "pgdown", "space":
		v.scrollTo(v.top + page)
	case "home", "ctrl+home":
		v.scrollTo(0)
		v.xoff = 0
	case "end", "ctrl+end":
		v.scrollTo(len(v.rows))
	case "left":
		v.xoff = max(0, v.xoff-hScrollStep)
	case "right":
		if !v.o.Prose {
			v.xoff += hScrollStep
		}
	case "n", "alt+down", "f7":
		v.move(true)
	case "p", "alt+up", "shift+f7":
		v.move(false)
	case "t":
		v.toggleLayout()
	case "w":
		v.toggleSpace()
	case "]", "[":
		return v.stepFile(e)
	case "g", "f12":
		if v.o.OnOpenLine == nil || v.m == nil {
			return false
		}
		v.rebuild()
		v.o.OnOpenLine(v.currentLine())
	case "y":
		if v.o.OnCopy == nil || v.o.Path == "" || v.m == nil {
			return false
		}
		v.rebuild()
		v.o.OnCopy(v.o.Path + ":" + strconv.Itoa(v.currentLine()+1))
	case "enter":
		v.expandNearest()
	default:
		return false
	}
	return true
}

func (v *View) HandleMouse(plugin.MouseEvent) bool { return false }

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
	used := 0
	for rank := 0; rank <= 7; rank++ {
		for i, h := range hints {
			if h.rank != rank {
				continue
			}
			need := draw.TextWidth(h.text)
			if used > 0 {
				need += draw.TextWidth(sep)
			}
			if used+need > budget {
				if rank == 0 {
					return ""
				}
				continue
			}
			keep[i], used = true, used+need
		}
	}
	text := ""
	for i, h := range hints {
		if keep[i] {
			if text != "" {
				text += sep
			}
			text += h.text
		}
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
	v.drawText(c, x, y, width-x, r.text, r.from, r.to, r.spans, code, line, word)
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
	v.drawText(c, x+off, y, width-off, cl.text, cl.from, cl.to, cl.spans, code, line, word)
}

func (v *View) drawFold(c draw.Canvas, x, y, width int, r row, pal palette) {
	c.Fill(draw.Rect{X: x, Y: y, W: width, H: 1}, pal.base)
	label := c.Icon(icons.Ellipsis) + " " + strconv.Itoa(r.folded) + " unchanged lines (Enter or click to show)"
	c.TextTruncated(x+2, y, width-3, label, pal.foldSt)
}

func (v *View) drawText(c draw.Canvas, x, y, width int, text string, from, to int, spans []gitstate.Span, code []markdown.Span, line, word draw.Style) {
	if width <= 0 {
		return
	}
	xoff := v.xoff
	if to > 0 {
		text, xoff = text[from:to], 0
	}
	for _, p := range layoutText(text, xoff, width) {
		at := from + p.start
		st := line
		if inSpans(spans, at) {
			st = word
		}
		if fg, ok := codeColor(c, code, at); ok {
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
