package themestudio

import (
	"mdoffice/internal/core/settings"
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type screen interface {
	draw(c draw.Canvas, focused bool)
	key(e plugin.KeyEvent) bool
	back()
	hint() []string
	paste(text string) bool
}

type studio struct {
	p       *Plugin
	h       plugin.Host
	lib     library
	handle  plugin.OverlayHandle
	browse  *browser
	screens []screen
	preview previewPane
	shown   *theme.Theme
	model   colourModel

	narrow        bool
	narrowPreview bool
}

func (s *studio) drawFooter(c draw.Canvas, y int, hints []string) {
	c.TextTruncated(1, y, c.Width()-2, joinHints(c.Icons(), hints), c.StyleOn(theme.TextMuted, theme.Dialog))
}

const (
	studioMaxWidth  = 118
	studioMaxHeight = 34
	narrowBelow     = 72
)

func (p *Plugin) openStudio(then func(*studio)) {
	if p.studio == nil {
		s := &studio{p: p, h: p.h, lib: library{p.h}}
		s.browse = newBrowser(s)
		s.screens = []screen{s.browse}
		p.studio = s
		s.handle = p.h.OpenOverlay(plugin.Overlay{
			Component: s, Title: "Theme Studio", Modal: true, NoDim: true, KeepOnEsc: true, DismissOutside: true,
			Measure: func(maxW, maxH int) (int, int) { return min(maxW, studioMaxWidth), min(maxH, studioMaxHeight) },
			OnClose: s.closed,
		})
		s.syncPreview()
	}
	if then != nil {
		then(p.studio)
	}
}

func (s *studio) closed() {
	s.p.studio = nil
	s.h.PreviewTheme(nil)
}

func (s *studio) close() { s.handle.Close() }

func (s *studio) top() screen { return s.screens[len(s.screens)-1] }

func (s *studio) push(sc screen) {
	s.screens = append(s.screens, sc)
	s.syncPreview()
}

func (s *studio) pop() {
	if len(s.screens) > 1 {
		s.screens = s.screens[:len(s.screens)-1]
	}
	s.syncPreview()
}

func (s *studio) editing() *editor {
	for i := len(s.screens) - 1; i >= 0; i-- {
		if e, ok := s.screens[i].(*editor); ok {
			return e
		}
	}
	return nil
}

func (s *studio) current() *theme.Theme {
	if e := s.editing(); e != nil && e.resolved != nil {
		return e.resolved
	}
	if t := s.browse.selected(); t != nil {
		return t
	}
	return s.h.Theme()
}

func (s *studio) syncPreview() {
	if s.browse == nil {
		return
	}
	if t := s.current(); t != s.shown {
		s.shown = t
		s.h.PreviewTheme(t)
	}
}

func (s *studio) resync() {
	s.shown = nil
	s.syncPreview()
}

func joinHints(ic icons.Set, parts []string) string {
	separator := " " + ic.Glyph(icons.MiddleDot) + " "
	return strings.Join(parts, separator)
}

func (s *studio) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	c.Fill(c.Bounds(), c.Style(theme.Dialog))
	if w < 24 || h < 6 {
		return
	}
	s.narrow = w < narrowBelow
	main := draw.Rect{W: w, H: h - 1}
	hints := s.top().hint()
	switch {
	case !s.narrow:
		leftW := draw.Clamp(w*2/5, 36, 48)
		s.top().draw(c.Sub(draw.Rect{W: leftW, H: main.H}), focused)
		border := c.StyleOn(theme.DialogBorder, theme.Dialog)
		c.FillWith(draw.Rect{X: leftW, W: 1, H: main.H}, c.Icon(icons.Splitter), border)
		s.drawPreview(c.Sub(draw.Rect{X: leftW + 1, W: w - leftW - 1, H: main.H}))
		hints = append(hints, "PgUp/PgDn scroll preview")
	case s.narrowPreview:
		s.drawPreview(c.Sub(main))
		hints = []string{"Up/Down scroll", "F6 or Esc back"}
	default:
		s.top().draw(c.Sub(main), focused)
		hints = append([]string{"F6 preview"}, hints...)
	}
	s.drawFooter(c, h-1, hints)
}

func (s *studio) drawPreview(c draw.Canvas) {
	w, h := c.Size()
	t := s.current()
	title := c.StyleOn(theme.DialogTitle, theme.Dialog)
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	kind := "light"
	if t.Dark {
		kind = "dark"
	}
	clear := s.h.Settings().UI.TransparentBackground
	toggle := "F7 transparent: off"
	if clear {
		toggle = "F7 transparent: on"
	}
	used := c.TextTruncated(1, 0, w-2, "Preview: "+t.Name, title)
	switch room := w - used - 3; {
	case room > len(kind)+len(toggle)+3:
		c.TextRight(w-1, 0, kind+" "+c.Icon(icons.MiddleDot)+" "+toggle, muted)
	case room > len(kind):
		c.TextRight(w-1, 0, kind, muted)
	}
	s.preview.draw(c.Sub(draw.Rect{Y: 1, W: w, H: h - 1}), t, c.Icons(), clear)
}

func (s *studio) HandleKey(e plugin.KeyEvent) bool {
	if e.Key == "f7" {
		if err := s.h.UpdateSettings(func(st *settings.Settings) { st.UI.TransparentBackground = !st.UI.TransparentBackground }); err != nil {
			s.h.Toast(plugin.ToastError, "Settings: "+err.Error())
		}
		return true
	}
	if s.narrow && e.Key == "f6" {
		s.narrowPreview = !s.narrowPreview
		return true
	}
	if s.narrow && s.narrowPreview {
		s.previewKey(e)
		return true
	}
	if !s.top().key(e) {
		switch e.Key {
		case "esc":
			s.top().back()
		case "pgup":
			s.preview.scrollBy(-8)
		case "pgdown":
			s.preview.scrollBy(8)
		}
	}
	return true
}

func (s *studio) previewKey(e plugin.KeyEvent) {
	switch e.Key {
	case "esc", "enter":
		s.narrowPreview = false
	case "up":
		s.preview.scrollBy(-1)
	case "down":
		s.preview.scrollBy(1)
	case "pgup":
		s.preview.scrollBy(-8)
	case "pgdown":
		s.preview.scrollBy(8)
	}
}

func (s *studio) HandleMouse(plugin.MouseEvent) bool { return false }

func (s *studio) HandlePaste(text string) bool { return s.top().paste(text) }

func (s *studio) Cancel() {
	if e, ok := s.top().(*editor); ok && e.dirty {
		e.s.h.Confirm(plugin.ConfirmOptions{
			Title: "Discard Changes", Message: e.def.Name + " has unsaved changes.",
			Buttons: []plugin.Button{{Label: "Discard", Danger: true}, {Label: "Keep Editing", Default: true}},
			OnChoice: func(choice int) {
				if choice == 0 {
					s.close()
				}
			},
		})
		return
	}
	s.close()
}

func (s *studio) startNewTheme() { s.browse.newTheme() }

func (s *studio) startImport() { s.browse.importTheme() }

func (s *studio) openEditor(def theme.Definition, isNew bool) {
	for len(s.screens) > 1 {
		s.screens = s.screens[:len(s.screens)-1]
	}
	s.push(newEditor(s, def, isNew))
}

func (s *studio) closeEditor(selectID string) {
	s.screens = s.screens[:1]
	s.browse.reload(selectID)
	s.resync()
}
