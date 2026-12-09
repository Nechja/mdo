package code

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	resultsPanelID   = "code.results"
	resultsTabWidth  = 4
	matchLeadContext = 24
)

type rowKind int

const (
	rowFile rowKind = iota
	rowHit
	rowContext
)

type match struct {
	line   int
	text   string
	ranges [][2]int
	define bool
}

type fileGroup struct {
	path      string
	matches   []match
	before    map[int]string
	after     map[int]string
	collapsed bool
}

type listRow struct {
	kind  rowKind
	group int
	match int
	line  int
	text  string
}

type resultList struct {
	groups   []fileGroup
	rows     []listRow
	selected int
	offset   int
	height   int
	reveal   bool
	total    int
}

func (l *resultList) reset() {
	*l = resultList{selected: -1}
}

func (l *resultList) add(groups ...fileGroup) {
	for _, g := range groups {
		l.groups = append(l.groups, g)
		l.total += len(g.matches)
	}
	l.rebuild()
}

func (l *resultList) rebuild() {
	var key [2]int
	had := l.selected >= 0 && l.selected < len(l.rows)
	if had {
		r := l.rows[l.selected]
		key = [2]int{r.group, r.match}
	}
	l.rows = l.rows[:0]
	for gi, g := range l.groups {
		l.rows = append(l.rows, listRow{kind: rowFile, group: gi, match: -1})
		if g.collapsed {
			continue
		}
		shown := map[int]bool{}
		for _, m := range g.matches {
			shown[m.line] = true
		}
		emitted := map[int]bool{}
		for mi, m := range g.matches {
			for _, ln := range keysBefore(g.before, m.line, shown) {
				if !emitted[ln] {
					emitted[ln] = true
					l.rows = append(l.rows, listRow{kind: rowContext, group: gi, match: -1, line: ln, text: g.before[ln]})
				}
			}
			emitted[m.line] = true
			l.rows = append(l.rows, listRow{kind: rowHit, group: gi, match: mi, line: m.line, text: m.text})
			for _, ln := range keysAfter(g.after, m.line, shown) {
				if !emitted[ln] {
					emitted[ln] = true
					l.rows = append(l.rows, listRow{kind: rowContext, group: gi, match: -1, line: ln, text: g.after[ln]})
				}
			}
		}
	}
	l.selected = -1
	for i, r := range l.rows {
		if had && r.group == key[0] && r.match == key[1] {
			l.selected = i
			break
		}
	}
	if l.selected < 0 && had {
		l.selected = l.firstHit()
	}
}

func keysBefore(m map[int]string, below int, stop map[int]bool) []int {
	from := below
	for from > 0 && !stop[from-1] {
		if _, ok := m[from-1]; !ok {
			break
		}
		from--
	}
	out := make([]int, 0, below-from)
	for ln := from; ln < below; ln++ {
		out = append(out, ln)
	}
	return out
}

func keysAfter(m map[int]string, above int, stop map[int]bool) []int {
	var out []int
	for ln := above + 1; !stop[ln]; ln++ {
		if _, ok := m[ln]; !ok {
			break
		}
		out = append(out, ln)
	}
	return out
}

func (l *resultList) firstHit() int {
	for i, r := range l.rows {
		if r.kind == rowHit {
			return i
		}
	}
	return -1
}

func (l *resultList) selectable(i int) bool {
	return i >= 0 && i < len(l.rows) && l.rows[i].kind != rowContext
}

func (l *resultList) move(delta int) {
	if len(l.rows) == 0 {
		return
	}
	i := l.selected
	if i < 0 {
		if delta > 0 {
			i = -1
		} else {
			i = len(l.rows)
		}
	}
	step := 1
	if delta < 0 {
		step = -1
	}
	for n := 0; n < abs(delta); n++ {
		j := i + step
		for j >= 0 && j < len(l.rows) && !l.selectable(j) {
			j += step
		}
		if j < 0 || j >= len(l.rows) {
			break
		}
		i = j
	}
	if l.selectable(i) {
		l.selected = i
		l.reveal = true
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (l *resultList) nextHit(from, step int) int {
	if len(l.rows) == 0 {
		return -1
	}
	n := len(l.rows)
	i := from
	for k := 0; k < n; k++ {
		i = ((i+step)%n + n) % n
		if l.rows[i].kind == rowHit {
			return i
		}
	}
	return -1
}

func (l *resultList) current() (listRow, bool) {
	if l.selected < 0 || l.selected >= len(l.rows) {
		return listRow{}, false
	}
	return l.rows[l.selected], true
}

func (l *resultList) toggle(group int, collapsed bool) {
	if group < 0 || group >= len(l.groups) {
		return
	}
	l.groups[group].collapsed = collapsed
	l.rebuild()
	for i, r := range l.rows {
		if r.kind == rowFile && r.group == group {
			l.selected, l.reveal = i, true
		}
	}
}

func (l *resultList) clamp() {
	if l.height <= 0 {
		return
	}
	if l.reveal && l.selected >= 0 {
		if l.selected < l.offset {
			l.offset = l.selected
		}
		if l.selected >= l.offset+l.height {
			l.offset = l.selected - l.height + 1
		}
	}
	l.reveal = false
	l.offset = max(0, min(l.offset, len(l.rows)-l.height))
}

func (l *resultList) handleKey(e plugin.KeyEvent, open func(listRow)) bool {
	switch e.Key {
	case "down":
		l.move(1)
	case "up":
		l.move(-1)
	case "pgdown":
		l.move(max(1, l.height-1))
	case "pgup":
		l.move(-max(1, l.height-1))
	case "ctrl+home":
		l.selected = -1
		l.move(1)
	case "ctrl+end":
		l.selected = -1
		l.move(-1)
	case "left":
		r, ok := l.current()
		if !ok {
			return false
		}
		l.toggle(r.group, true)
	case "right":
		r, ok := l.current()
		if !ok || r.kind != rowFile {
			return false
		}
		l.toggle(r.group, false)
	case "enter":
		r, ok := l.current()
		if !ok {
			return false
		}
		if r.kind == rowFile {
			l.toggle(r.group, !l.groups[r.group].collapsed)
			return true
		}
		open(r)
	default:
		return false
	}
	return true
}

type rowPainter struct {
	p     *Plugin
	c     draw.Canvas
	base  draw.Style
	sel   draw.Style
	muted draw.Style
	hit   draw.Style
	numW  int
}

func (l *resultList) draw(c draw.Canvas, p *Plugin, focused bool, open func(listRow)) {
	w, h := c.Size()
	l.height = h
	l.clamp()
	base := c.Style(theme.Sidebar)
	c.Fill(c.Bounds(), base)
	sel := c.Style(theme.SidebarItemSelected)
	if !focused {
		sel = c.StyleOn(theme.Text, theme.Sidebar).WithBG(c.Style(theme.CurrentLine).BG)
	}
	numW := 1
	for _, g := range l.groups {
		for _, m := range g.matches {
			numW = max(numW, len(strconv.Itoa(m.line+1)))
		}
	}
	bar := draw.Scrollbar{Total: len(l.rows), Visible: h, Offset: l.offset}
	rowW := w
	if bar.Needed() && w > 1 {
		rowW = w - 1
	}
	rp := rowPainter{p: p, c: c.Sub(draw.Rect{W: rowW, H: h}), base: base, sel: sel,
		muted: c.StyleOn(theme.TextMuted, theme.Sidebar), hit: c.Style(theme.FindMatch), numW: numW}
	for y := 0; y < h && l.offset+y < len(l.rows); y++ {
		i := l.offset + y
		rp.row(y, l.rows[i], l.groups[l.rows[i].group], i == l.selected)
	}
	c.OnMouse(draw.Rect{W: rowW, H: h}, func(e draw.MouseEvent) {
		switch e.Action {
		case draw.MouseWheel:
			l.offset = max(0, min(l.offset+3*e.WheelY, len(l.rows)-l.height))
		case draw.MousePress:
			i := l.offset + e.Y
			if e.Button != draw.ButtonLeft || !l.selectable(i) {
				return
			}
			l.selected = i
			r := l.rows[i]
			if r.kind == rowFile {
				l.toggle(r.group, !l.groups[r.group].collapsed)
				return
			}
			open(r)
		}
	})
	if rowW < w {
		bar.Draw(c, draw.Rect{X: rowW, W: 1, H: h}, func(offset int) { l.offset = offset })
	}
}

func (rp rowPainter) row(y int, r listRow, g fileGroup, selected bool) {
	c := rp.c
	w := c.Width()
	st := rp.base
	if selected {
		st = rp.sel
		c.Fill(draw.Rect{Y: y, W: w, H: 1}, st)
	}
	switch r.kind {
	case rowFile:
		chevron := icons.ChevronDown
		if g.collapsed {
			chevron = icons.ChevronRight
		}
		x := 1
		x += c.Text(x, y, c.Icon(chevron)+" ", st)
		x += c.Text(x, y, c.Icon(c.Icons().ForFile(g.path))+" ", st)
		rel := rp.p.rel(g.path)
		dir, name := splitDir(rel)
		x += c.TextMax(x, y, w-x, name, st.With(draw.Bold))
		if dir != "" && x+2 < w {
			x += c.TextMax(x+1, y, w-x-1, dir, rp.mutedOn(st, selected)) + 1
		}
		count := " " + strconv.Itoa(len(g.matches))
		if x+draw.TextWidth(count)+1 < w {
			c.TextRight(w-1, y, count, rp.mutedOn(st, selected))
		}
	case rowHit, rowContext:
		num := strconv.Itoa(r.line + 1)
		lineSt := rp.mutedOn(st, selected)
		c.TextRight(3+rp.numW, y, num, lineSt)
		x := 5 + rp.numW
		var ranges [][2]int
		textSt := st
		if r.kind == rowHit {
			ranges = g.matches[r.match].ranges
		} else {
			textSt = lineSt
		}
		text, shifted := excerpt(r.text, ranges, w-x)
		drawRanges(c, x, y, w-x, text, shifted, textSt, rp.hit.Over(textSt))
	}
}

func (rp rowPainter) mutedOn(st draw.Style, selected bool) draw.Style {
	if selected {
		return rp.muted.WithBG(st.BG)
	}
	return rp.muted
}

func splitDir(rel string) (dir, name string) {
	i := strings.LastIndexByte(rel, '/')
	if i < 0 {
		return "", rel
	}
	return rel[:i], rel[i+1:]
}

func excerpt(line string, ranges [][2]int, width int) (string, [][2]int) {
	expanded, mapped := expandTabs(line, ranges)
	cut := 0
	if len(mapped) > 0 && width > 0 {
		start := mapped[0][0]
		if draw.TextWidth(expanded[cut:start]) > max(width-matchLeadContext, matchLeadContext) {
			cut = start - matchLeadContext
			for cut > 0 && !utf8Start(expanded[cut]) {
				cut--
			}
			out := "…" + expanded[cut:]
			return out, shift(mapped, len("…")-cut)
		}
	}
	return expanded[cut:], shift(mapped, -cut)
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

func shift(ranges [][2]int, by int) [][2]int {
	out := make([][2]int, 0, len(ranges))
	for _, r := range ranges {
		a, b := r[0]+by, r[1]+by
		if b <= 0 {
			continue
		}
		out = append(out, [2]int{max(a, 0), b})
	}
	return out
}

func expandTabs(line string, ranges [][2]int) (string, [][2]int) {
	if !strings.Contains(line, "\t") {
		return line, ranges
	}
	var sb strings.Builder
	offsets := make([]int, len(line)+1)
	col := 0
	for i := 0; i < len(line); i++ {
		offsets[i] = sb.Len()
		if line[i] == '\t' {
			n := resultsTabWidth - col%resultsTabWidth
			sb.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		sb.WriteByte(line[i])
		if utf8Start(line[i]) {
			col++
		}
	}
	offsets[len(line)] = sb.Len()
	out := make([][2]int, len(ranges))
	for i, r := range ranges {
		out[i] = [2]int{offsets[min(r[0], len(line))], offsets[min(r[1], len(line))]}
	}
	return sb.String(), out
}

func drawRanges(c draw.Canvas, x, y, width int, s string, ranges [][2]int, base, hit draw.Style) {
	used := 0
	buffer.EachCluster(s, func(start, end, cw int) bool {
		if used+cw > width {
			return false
		}
		st := base
		for _, r := range ranges {
			if start < r[1] && end > r[0] {
				st = hit
				break
			}
		}
		c.TextMax(x+used, y, cw, s[start:end], st)
		used += cw
		return true
	})
}
