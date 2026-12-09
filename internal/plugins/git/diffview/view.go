package diffview

import (
	"strconv"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type Options struct {
	Title      string
	Old, New   []string
	Plain      bool
	Binary     bool
	Line       int
	SideBySide bool
	OnLayout   func(sideBySide bool)
	OnOpenTab  func()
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
	top      int
	xoff     int
	change   int
	height   int
	width    int
	pending  int
	reveal   bool
}

func New(o Options) *View {
	v := &View{o: o, change: -1, pending: -1}
	if o.Binary {
		return v
	}
	v.m = newModel(o.Old, o.New, o.Plain)
	switch {
	case o.Line < 0 && len(v.m.hunks) > 0:
		v.change = 0
		v.reveal = true
	case o.Line >= 0:
		v.pending = o.Line
	}
	return v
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
	if v.built && v.builtFor == side {
		return
	}
	anchor := v.anchorLine()
	v.rows = v.m.rows(side)
	v.firsts = hunkRows(v.rows, len(v.m.hunks))
	v.built, v.builtFor, v.side = true, side, side
	if anchor >= 0 {
		v.top = v.rowForLine(anchor)
	}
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
	row := v.firsts[v.change]
	if row >= 0 {
		v.scrollTo(row - v.height/3)
	}
}

func (v *View) toggleLayout() {
	if v.o.Plain {
		return
	}
	v.o.SideBySide = !v.o.SideBySide
	if v.o.OnLayout != nil {
		v.o.OnLayout(v.o.SideBySide)
	}
}

func (v *View) expandFold(index int) bool {
	if index < 0 || index >= len(v.rows) || v.rows[index].kind != fold {
		return false
	}
	v.m.expanded[v.rows[index].fold] = true
	v.rows = v.m.rows(v.side)
	v.firsts = hunkRows(v.rows, len(v.m.hunks))
	return true
}

func (v *View) HandleKey(e plugin.KeyEvent) bool {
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
		v.xoff += hScrollStep
	case "n", "alt+down", "f7":
		v.move(true)
	case "p", "alt+up", "shift+f7":
		v.move(false)
	case "t":
		v.toggleLayout()
	case "enter":
		for i := v.top; i < min(len(v.rows), v.top+v.height); i++ {
			if v.expandFold(i) {
				return true
			}
		}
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

func styles(c draw.Canvas) palette {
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
	return p
}

func (v *View) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	pal := styles(c)
	c.Clear(pal.base)
	if w < 4 || h < 2 {
		return
	}
	v.width = w
	v.height = h - 1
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
	v.drawHeader(c.Sub(draw.Rect{W: w, H: 1}), pal)
	body := c.Sub(draw.Rect{Y: 1, W: w, H: v.height})
	switch {
	case v.o.Binary:
		body.TextCentered(draw.Rect{W: w, H: v.height}, "Binary file "+c.Icon(icons.Dash)+" no text diff", pal.sign)
		return
	case v.m == nil || !v.o.Plain && len(v.m.hunks) == 0:
		body.TextCentered(draw.Rect{W: w, H: v.height}, "No changes", pal.sign)
		return
	}
	bar := draw.Scrollbar{Total: len(v.rows), Visible: v.height, Offset: v.top, WheelStep: wheelStep}
	width := w
	if bar.Needed() {
		width--
	}
	digits := len(strconv.Itoa(max(len(v.o.Old), len(v.o.New), 1)))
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

func (v *View) drawHeader(c draw.Canvas, pal palette) {
	w := c.Width()
	bg := c.Style(theme.Dialog)
	c.Clear(bg)
	right := ""
	if n := v.ChangeCount(); n > 0 {
		right = "change " + strconv.Itoa(max(v.change, 0)+1) + " of " + strconv.Itoa(n)
		if w >= 70 {
			right += "  n/p next/prev"
		}
	} else if !v.o.Plain && !v.o.Binary {
		right = "no changes"
	}
	if !v.o.Plain && !v.o.Binary && w >= 90 {
		mode := "side-by-side"
		if v.sideActive() {
			mode = "inline"
		}
		right += "  t " + mode
	}
	if v.o.OnOpenTab != nil && w >= 80 {
		right += "  o open as tab"
	}
	if w >= 50 {
		right += "  Esc close"
	}
	rw := draw.TextWidth(right)
	if rw+12 > w {
		right, rw = "", 0
	}
	c.TextTruncated(1, 0, max(0, w-rw-3), v.o.Title, pal.header)
	if right != "" {
		c.TextRight(w-1, 0, right, pal.headerMuted)
	}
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
		c.Text(x, y, sign, pal.sign.WithBG(line.BG))
		x += 2
	}
	v.drawText(c, x, y, width-x, r.text, r.spans, line, word)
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
	v.drawText(c, x+off, y, width-off, cl.text, cl.spans, line, word)
}

func (v *View) drawFold(c draw.Canvas, x, y, width int, r row, pal palette) {
	c.Fill(draw.Rect{X: x, Y: y, W: width, H: 1}, pal.base)
	label := c.Icon(icons.Ellipsis) + " " + strconv.Itoa(r.folded) + " unchanged lines (Enter or click to show)"
	c.TextTruncated(x+2, y, width-3, label, pal.foldSt)
}

func (v *View) drawText(c draw.Canvas, x, y, width int, text string, spans []gitstate.Span, line, word draw.Style) {
	if width <= 0 {
		return
	}
	for _, p := range layoutText(text, v.xoff, width) {
		st := line
		if inSpans(spans, p.start) {
			st = word
		}
		c.Set(x+p.col, y, p.text, p.width, st)
	}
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
