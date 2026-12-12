package diffview

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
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
