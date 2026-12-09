package deck

import (
	"fmt"
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
	"mdoffice/internal/ui/draw"
)

const (
	panelMinNumberWidth = 4
	panelMinThumbWidth  = 18
	panelMinThumbRows   = 12
)

type slidesPanel struct {
	p        *Plugin
	selected int
	shown    int
	top      int
	entry    int
	count    int
	height   int
	numbers  int
}

func (p *Plugin) registerPanel() {
	p.panel = &slidesPanel{p: p, shown: -1}
	p.h.AddPanel(plugin.Panel{ID: panelID, Title: "Slides", Icon: icons.Deck, Dock: plugin.DockLeft, Order: 30, Component: p.panel})
}

func (s *slidesPanel) document() (plugin.Document, *docState) {
	d := s.p.h.ActiveDocument()
	if d == nil {
		return nil, nil
	}
	return d, s.p.state(d)
}

func (s *slidesPanel) totalRows() int { return s.count*s.entry + 1 }

func (s *slidesPanel) maxTop() int { return max(0, s.totalRows()-s.height) }

func (s *slidesPanel) reveal() {
	y := s.selected * s.entry
	if y < s.top {
		s.top = y
	}
	if bottom := y + max(s.entry-1, 1); bottom > s.top+s.height {
		s.top = bottom - s.height
	}
	s.top = min(max(s.top, 0), s.maxTop())
}

func (s *slidesPanel) Draw(c draw.Canvas, focused bool) {
	surface := c.Style(theme.Sidebar)
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	c.Clear(surface)
	d, st := s.document()
	if d == nil {
		c.TextTruncated(2, 1, c.Width()-3, "No document open", muted)
		return
	}
	width, height := c.Size()
	current := st.slideAt(d.Buffer().Cursor().Line)
	if !focused {
		s.selected = current
	}
	s.count, s.height = st.count(), height
	s.numbers = max(panelMinNumberWidth, len(strconv.Itoa(s.count))+3)
	s.selected = min(max(s.selected, 0), s.count-1)
	thumbWidth := width - s.numbers - 2
	thumbHeight := 0
	s.entry = 1
	if thumbWidth >= panelMinThumbWidth && height >= panelMinThumbRows {
		thumbHeight = min(max(thumbWidth*9/32, 3), 6)
		s.entry = thumbHeight + 2
	}
	if s.selected != s.shown {
		s.shown = s.selected
		s.reveal()
	}
	s.top = min(max(s.top, 0), s.maxTop())
	for i := s.top / s.entry; i < s.count; i++ {
		y := i*s.entry - s.top
		if y >= height {
			break
		}
		s.drawEntry(c, st, i, y, current)
		if thumbHeight > 0 {
			s.drawThumb(c, st, i, draw.Rect{X: s.numbers, Y: y + 1, W: thumbWidth, H: thumbHeight})
		}
	}
	if y := s.count*s.entry - s.top; y < height {
		c.TextTruncated(s.numbers, y, width-s.numbers-1, "+ New slide", muted)
	}
	bar := draw.Scrollbar{Total: s.totalRows(), Visible: height, Offset: s.top, WheelStep: 3}
	if bar.Needed() {
		bar.Draw(c, draw.Rect{X: width - 1, W: 1, H: height}, func(offset int) { s.top = min(max(offset, 0), s.maxTop()) })
	}
}

func (s *slidesPanel) drawEntry(c draw.Canvas, st *docState, i, y, current int) {
	width := c.Width()
	text := c.StyleOn(theme.SidebarItem, theme.Sidebar)
	number := c.StyleOn(theme.TextMuted, theme.Sidebar)
	if i == s.selected {
		text = c.Style(theme.SidebarItemSelected)
		number = text
		c.Fill(draw.Rect{Y: y, W: width - 1, H: 1}, text)
	}
	if i == current {
		accent := c.StyleOn(theme.SidebarDirectory, theme.Sidebar)
		c.Set(0, y, slide.GlyphsFor(c.Icons()).Bar, 1, draw.Style{FG: accent.FG, BG: text.BG})
		text = text.With(draw.Bold)
		number = number.With(draw.Bold)
	}
	c.TextRight(s.numbers-1, y, fmt.Sprintf("%d", i+1), number)
	c.TextTruncated(s.numbers, y, width-s.numbers-2, s.p.slideTitle(st, i), text)
}

func (s *slidesPanel) drawThumb(c draw.Canvas, st *docState, i int, r draw.Rect) {
	c.Fill(r, c.StyleOn(theme.Text, theme.EditorBG))
	if page := s.p.page(st, i, r.W, r.H, true); page != nil {
		page.Draw(c.Sub(r), 1<<20, 0)
	}
}

func (s *slidesPanel) jump(d plugin.Document, st *docState, index int) {
	if index < 0 || index >= st.count() {
		return
	}
	s.p.h.RevealPosition(d, buffer.Pos{Line: firstContentLine(st.lines, st.slides[index])})
}

func (s *slidesPanel) move(delta int) {
	s.selected = min(max(s.selected+delta, 0), max(s.count-1, 0))
}

func (s *slidesPanel) HandleKey(e plugin.KeyEvent) bool {
	d, st := s.document()
	if d == nil {
		return false
	}
	page := max(1, s.height/max(s.entry, 1))
	switch e.Key {
	case "up":
		s.move(-1)
	case "down":
		s.move(1)
	case "pgup":
		s.move(-page)
	case "pgdown":
		s.move(page)
	case "home":
		s.selected = 0
	case "end":
		s.selected = max(st.count()-1, 0)
	case "enter":
		s.jump(d, st, s.selected)
		s.p.h.FocusEditor()
	case "alt+up":
		s.reorder(d, -1)
	case "alt+down":
		s.reorder(d, 1)
	case "delete":
		s.p.deleteSlide(d, s.selected)
	case "ctrl+z":
		s.history(d, "editor.undo")
	case "ctrl+y":
		s.history(d, "editor.redo")
	default:
		return false
	}
	return true
}

func slideText(st *docState, index int) string {
	if index < 0 || index >= st.count() {
		return ""
	}
	return strings.Join(trimBlankLines(slideBody(st.lines, st.slides[index])), "\n")
}

func (st *docState) nearestWithText(text string, around int) (int, bool) {
	best, found := 0, false
	for i := range st.slides {
		if slideText(st, i) != text {
			continue
		}
		if !found || abs(i-around) < abs(best-around) {
			best, found = i, true
		}
	}
	return best, found
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (s *slidesPanel) history(d plugin.Document, command string) {
	h := s.p.h
	followed := slideText(s.p.fresh(d), s.selected)
	version := d.Buffer().Version()
	h.FocusEditor()
	h.RunCommand(command)
	h.FocusPanel(panelID)
	st := s.p.fresh(d)
	s.selected = st.slideAt(d.Buffer().Cursor().Line)
	if d.Buffer().Version() == version || followed == "" {
		return
	}
	if index, ok := st.nearestWithText(followed, s.selected); ok && index != s.selected {
		s.selected = index
		s.jump(d, st, index)
	}
}

func (s *slidesPanel) reorder(d plugin.Document, delta int) {
	if s.p.moveSlide(d, s.selected, delta) {
		s.selected += delta
	}
}

func (s *slidesPanel) indexAt(y int) (index int, add, ok bool) {
	if s.entry <= 0 || y < 0 {
		return 0, false, false
	}
	row := y + s.top
	index = row / s.entry
	switch {
	case index < s.count:
		return index, false, true
	case row == s.count*s.entry:
		return 0, true, true
	}
	return 0, false, false
}

func (s *slidesPanel) HandleMouse(e plugin.MouseEvent) bool {
	d, st := s.document()
	if d == nil {
		return false
	}
	switch e.Action {
	case draw.MouseWheel:
		s.top = min(max(s.top+3*e.WheelY, 0), s.maxTop())
	case draw.MousePress:
		index, add, ok := s.indexAt(e.Y)
		switch {
		case !ok:
			return false
		case add:
			if e.Button == draw.ButtonLeft {
				s.p.newSlide(d, st.count()-1)
			}
		case e.Button == draw.ButtonLeft:
			s.selected = index
			s.jump(d, st, index)
			s.p.h.FocusEditor()
		case e.Button == draw.ButtonRight:
			s.selected = index
			s.p.h.PopupMenu(e.ScreenX, e.ScreenY, s.contextMenu(d, index))
		}
	default:
		return false
	}
	return true
}

func (s *slidesPanel) contextMenu(d plugin.Document, index int) []plugin.MenuItem {
	p := s.p
	return []plugin.MenuItem{
		plugin.ActionItem("Present from Here", func() {
			s.jump(d, p.fresh(d), index)
			p.present(startAtLine)
		}),
		plugin.Separator(),
		plugin.ActionItem("New Slide After", func() { p.newSlide(d, index) }),
		plugin.ActionItem("Duplicate Slide", func() { p.duplicateSlide(d, index) }),
		plugin.ActionItem("Delete Slide", func() { p.deleteSlide(d, index) }),
		plugin.Separator(),
		{Title: "Move Slide Up", Enabled: func() bool { return index > 0 }, Run: func() { p.moveSlide(d, index, -1) }},
		{Title: "Move Slide Down", Enabled: func() bool { return index < p.fresh(d).count()-1 }, Run: func() { p.moveSlide(d, index, 1) }},
	}
}
