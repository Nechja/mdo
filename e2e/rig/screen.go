package rig

import (
	"fmt"
	"strings"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
)

type UnderlineStyle int

const (
	UnderlineNone UnderlineStyle = iota
	UnderlineSingle
	UnderlineDouble
	UnderlineCurly
	UnderlineDotted
	UnderlineDashed
)

func (u UnderlineStyle) String() string {
	switch u {
	case UnderlineNone:
		return "none"
	case UnderlineSingle:
		return "single"
	case UnderlineDouble:
		return "double"
	case UnderlineCurly:
		return "curly"
	case UnderlineDotted:
		return "dotted"
	case UnderlineDashed:
		return "dashed"
	}
	return fmt.Sprintf("UnderlineStyle(%d)", int(u))
}

type CursorShape int

const (
	CursorBlock CursorShape = iota
	CursorUnderline
	CursorBar
)

func (c CursorShape) String() string {
	switch c {
	case CursorBlock:
		return "block"
	case CursorUnderline:
		return "underline"
	case CursorBar:
		return "bar"
	}
	return fmt.Sprintf("CursorShape(%d)", int(c))
}

type MouseMode int

const (
	MouseOff MouseMode = iota

	MouseClicks

	MouseCellMotion

	MouseAllMotion
)

func (m MouseMode) String() string {
	switch m {
	case MouseOff:
		return "off"
	case MouseClicks:
		return "clicks"
	case MouseCellMotion:
		return "cell-motion"
	case MouseAllMotion:
		return "all-motion"
	}
	return fmt.Sprintf("MouseMode(%d)", int(m))
}

type Cell struct {
	Content string

	Width int

	Fg, Bg Color

	UnderlineColor Color
	Underline      UnderlineStyle

	Bold, Faint, Italic, Strike, Reverse, Blink, Conceal bool

	Link string
}

func (c Cell) Rune() rune {
	if c.Content == "" {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(c.Content)
	return r
}

func (c Cell) Underlined() bool { return c.Underline != UnderlineNone }

func (c Cell) String() string {
	var attrs []string
	for _, a := range []struct {
		on   bool
		name string
	}{
		{c.Bold, "bold"}, {c.Faint, "faint"}, {c.Italic, "italic"}, {c.Strike, "strike"},
		{c.Reverse, "reverse"}, {c.Blink, "blink"}, {c.Conceal, "conceal"},
	} {
		if a.on {
			attrs = append(attrs, a.name)
		}
	}
	if c.Underlined() {
		u := "underline=" + c.Underline.String()
		if !c.UnderlineColor.Default {
			u += "/" + c.UnderlineColor.String()
		}
		attrs = append(attrs, u)
	}
	if c.Link != "" {
		attrs = append(attrs, "link="+c.Link)
	}
	s := fmt.Sprintf("%q fg=%s bg=%s", c.Content, c.Fg, c.Bg)
	if len(attrs) > 0 {
		s += " " + strings.Join(attrs, " ")
	}
	return s
}

type Pos struct{ X, Y int }

type Screen struct {
	cols, rows int
	cells      []Cell

	Cursor        Pos
	CursorVisible bool
	CursorShape   CursorShape
	CursorBlink   bool

	Title string

	AltScreen bool

	Mouse    MouseMode
	MouseSGR bool

	BracketedPaste bool

	FocusEvents bool

	KittyKeyboard int

	Clipboard []ClipboardWrite
	Graphics  []string

	DefaultFg, DefaultBg Color

	Exited bool
}

func (s *Screen) Size() (cols, rows int) { return s.cols, s.rows }

func (s *Screen) Cell(x, y int) Cell {
	if x < 0 || y < 0 || x >= s.cols || y >= s.rows {
		return Cell{Content: " ", Width: 1, Fg: DefaultColor, Bg: DefaultColor, UnderlineColor: DefaultColor}
	}
	return s.cells[y*s.cols+x]
}

func (s *Screen) rowText(y int) (string, map[int]int) {
	var b strings.Builder
	cols := map[int]int{}
	for x := 0; x < s.cols; x++ {
		c := s.Cell(x, y)
		if c.Width == 0 {
			continue
		}
		cols[b.Len()] = x
		if c.Content == "" {
			b.WriteByte(' ')
		} else {
			b.WriteString(c.Content)
		}
	}
	return strings.TrimRight(b.String(), " "), cols
}

func (s *Screen) Line(y int) string {
	if y < 0 || y >= s.rows {
		return ""
	}
	text, _ := s.rowText(y)
	return text
}

func (s *Screen) Lines() []string {
	lines := make([]string, s.rows)
	for y := range lines {
		lines[y] = s.Line(y)
	}
	return lines
}

func (s *Screen) Text() string {
	lines := s.Lines()
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func (s *Screen) Contains(text string) bool {
	_, _, ok := s.Find(text)
	return ok
}

func (s *Screen) Find(text string) (x, y int, ok bool) {
	if all := s.find(text, 1); len(all) > 0 {
		return all[0].X, all[0].Y, true
	}
	return 0, 0, false
}

func (s *Screen) FindAll(text string) []Pos {
	return s.find(text, -1)
}

func (s *Screen) find(text string, limit int) []Pos {
	if text == "" {
		return nil
	}
	var found []Pos
	for y := 0; y < s.rows; y++ {
		row, cols := s.rowText(y)
		for from := 0; from <= len(row); {
			i := strings.Index(row[from:], text)
			if i < 0 {
				break
			}
			at := from + i
			from = at + len(text)
			x, ok := cols[at]
			if !ok {

				continue
			}
			found = append(found, Pos{X: x, Y: y})
			if limit > 0 && len(found) == limit {
				return found
			}
		}
	}
	return found
}

func (s *Screen) Region(x, y, w, h int) *Screen {
	x0, y0 := max(x, 0), max(y, 0)
	x1, y1 := min(x+w, s.cols), min(y+h, s.rows)
	r := *s
	r.cols, r.rows = max(x1-x0, 0), max(y1-y0, 0)
	r.cells = make([]Cell, 0, r.cols*r.rows)
	for cy := y0; cy < y1; cy++ {
		r.cells = append(r.cells, s.cells[cy*s.cols+x0:cy*s.cols+x1]...)
	}
	r.Cursor = Pos{X: s.Cursor.X - x0, Y: s.Cursor.Y - y0}
	if r.Cursor.X < 0 || r.Cursor.Y < 0 || r.Cursor.X >= r.cols || r.Cursor.Y >= r.rows {
		r.CursorVisible = false
	}
	return &r
}

func (s *Screen) Dump() string {
	var b strings.Builder
	cursor := fmt.Sprintf("(%d,%d) hidden", s.Cursor.X, s.Cursor.Y)
	if s.CursorVisible {
		cursor = fmt.Sprintf("(%d,%d) %s", s.Cursor.X, s.Cursor.Y, s.CursorShape)
	}
	fmt.Fprintf(&b, "screen %dx%d  cursor=%s  alt=%t  mouse=%s  paste=%t  title=%q",
		s.cols, s.rows, cursor, s.AltScreen, s.Mouse, s.BracketedPaste, s.Title)
	if s.Exited {
		b.WriteString("  (program exited)")
	}
	b.WriteByte('\n')

	const gutter = "     "
	if s.cols > 10 {
		b.WriteString(gutter)
		for x := 0; x < s.cols; x++ {
			if x%10 == 0 {
				b.WriteString(fmt.Sprint(x / 10 % 10))
			} else {
				b.WriteByte(' ')
			}
		}
		b.WriteByte('\n')
	}
	b.WriteString(gutter)
	for x := 0; x < s.cols; x++ {
		b.WriteString(fmt.Sprint(x % 10))
	}
	b.WriteByte('\n')

	rule := strings.Repeat("─", s.cols)
	b.WriteString("    ┌" + rule + "┐\n")
	for y := 0; y < s.rows; y++ {
		fmt.Fprintf(&b, "%3d │", y)
		for x := 0; x < s.cols; x++ {
			c := s.Cell(x, y)
			switch {
			case c.Width == 0:
			case c.Content == "":
				b.WriteByte(' ')
			default:
				b.WriteString(c.Content)
			}
		}
		b.WriteString("│\n")
	}
	b.WriteString("    └" + rule + "┘")
	return b.String()
}

func (tm *Term) Screen() *Screen {
	tm.s.mu.Lock()
	defer tm.s.mu.Unlock()
	return tm.s.snapshotLocked()
}

func (s *session) snapshotLocked() *Screen {
	if s.snap != nil && s.snapSeq == s.seq {
		return s.snap
	}
	em := s.em
	cols, rows := em.Width(), em.Height()
	snap := &Screen{
		cols:           cols,
		rows:           rows,
		cells:          make([]Cell, cols*rows),
		Title:          s.title,
		AltScreen:      em.IsAltScreen(),
		MouseSGR:       s.modes[ansi.ModeMouseExtSgr.Mode()],
		BracketedPaste: s.modes[ansi.ModeBracketedPaste.Mode()],
		FocusEvents:    s.modes[ansi.ModeFocusEvent.Mode()],
		Clipboard:      append([]ClipboardWrite(nil), s.clipboard...),
		Graphics:       append([]string(nil), s.graphics...),
		DefaultFg:      fromColor(em.ForegroundColor()),
		DefaultBg:      fromColor(em.BackgroundColor()),
		Exited:         s.exited,
	}
	switch {
	case s.modes[ansi.ModeMouseAnyEvent.Mode()]:
		snap.Mouse = MouseAllMotion
	case s.modes[ansi.ModeMouseButtonEvent.Mode()]:
		snap.Mouse = MouseCellMotion
	case s.modes[ansi.ModeMouseNormal.Mode()], s.modes[ansi.ModeMouseX10.Mode()]:
		snap.Mouse = MouseClicks
	}
	if len(s.kitty) > 0 {
		snap.KittyKeyboard = s.kitty[len(s.kitty)-1]
	}

	pos := em.CursorPosition()
	snap.Cursor = Pos{X: pos.X, Y: pos.Y}
	snap.CursorVisible = !em.CursorHidden()
	style, blink := em.CursorStyle()
	snap.CursorBlink = blink
	switch style {
	case vt.CursorUnderline:
		snap.CursorShape = CursorUnderline
	case vt.CursorBar:
		snap.CursorShape = CursorBar
	default:
		snap.CursorShape = CursorBlock
	}

	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			snap.cells[y*cols+x] = fromCell(em.CellAt(x, y))
		}
	}
	s.snap, s.snapSeq = snap, s.seq
	return snap
}

func fromCell(c *uv.Cell) Cell {
	if c == nil {
		return Cell{Content: " ", Width: 1, Fg: DefaultColor, Bg: DefaultColor, UnderlineColor: DefaultColor}
	}
	cell := Cell{
		Content:        c.Content,
		Width:          c.Width,
		Fg:             fromColor(c.Style.Fg),
		Bg:             fromColor(c.Style.Bg),
		UnderlineColor: fromColor(c.Style.UnderlineColor),
		Underline:      UnderlineStyle(c.Style.Underline),
		Bold:           c.Style.Attrs&uv.AttrBold != 0,
		Faint:          c.Style.Attrs&uv.AttrFaint != 0,
		Italic:         c.Style.Attrs&uv.AttrItalic != 0,
		Strike:         c.Style.Attrs&uv.AttrStrikethrough != 0,
		Reverse:        c.Style.Attrs&uv.AttrReverse != 0,
		Blink:          c.Style.Attrs&(uv.AttrBlink|uv.AttrRapidBlink) != 0,
		Conceal:        c.Style.Attrs&uv.AttrConceal != 0,
		Link:           c.Link.URL,
	}
	if cell.Width > 0 && cell.Content == "" {
		cell.Content = " "
	}
	return cell
}
