package themestudio

import (
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

type exportView struct {
	s       *studio
	handle  plugin.OverlayHandle
	text    string
	lines   []string
	footer  string
	offset  int
	page    int
	buttons widget.Buttons
	copied  bool
}

const exportWidth = 64

func openExport(s *studio, t *theme.Theme) {
	text := s.lib.exportText(t)
	v := &exportView{s: s, text: text, lines: strings.Split(strings.TrimRight(text, "\n"), "\n")}
	v.footer = "A template: save it as themes/" + t.ID + "-copy.toml"
	if !isBuiltin(t.ID) {
		v.footer = "Stored at themes/" + t.ID + ".toml"
	}
	width := exportWidth
	for _, line := range v.lines {
		width = max(width, draw.TextWidth(line)+4)
	}
	v.buttons.Items = []plugin.Button{{Label: "Copy", Default: true}, {Label: "Close"}}
	v.buttons.OnPress = func(i int) {
		if i == 0 {
			s.h.CopyText(v.text)
			v.copied = true
			return
		}
		v.handle.Close()
	}
	v.handle = s.h.OpenOverlay(plugin.Overlay{
		Component: v, Title: "Export: " + t.Name, Modal: true, DismissOutside: true,
		Measure: func(maxW, maxH int) (int, int) { return min(maxW, width), min(maxH, len(v.lines)+4) },
	})
}

func (v *exportView) scroll(delta int) {
	v.offset = draw.Clamp(v.offset+delta, 0, len(v.lines)-v.page)
}

func (v *exportView) HandleKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "up":
		v.scroll(-1)
	case "down":
		v.scroll(1)
	case "pgup":
		v.scroll(-v.page)
	case "pgdown":
		v.scroll(v.page)
	case "c", "ctrl+c":
		v.buttons.OnPress(0)
	case "esc":
		return false
	default:
		return v.buttons.HandleKey(e)
	}
	return true
}

func (v *exportView) HandleMouse(plugin.MouseEvent) bool { return false }

func (v *exportView) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	c.Fill(c.Bounds(), c.Style(theme.Dialog))
	if h < 4 {
		return
	}
	v.page = h - 3
	v.scroll(0)
	code := c.Style(theme.CodePlain).Over(c.Style(theme.MDCodeBlock).Over(c.Style(theme.Text).Over(c.Style(theme.EditorBG))))
	area := draw.Rect{W: w, H: v.page}
	c.Fill(area, code)
	bar := draw.Scrollbar{Total: len(v.lines), Visible: v.page, Offset: v.offset}
	for y := 0; y < v.page && v.offset+y < len(v.lines); y++ {
		c.TextTruncated(1, y, w-3, v.lines[v.offset+y], code)
	}
	c.OnMouse(area, func(e draw.MouseEvent) {
		if e.Action == draw.MouseWheel {
			v.scroll(3 * e.WheelY)
		}
	})
	bar.Draw(c, draw.Rect{X: w - 1, W: 1, H: v.page}, func(offset int) { v.offset = offset })
	footer, st := v.footer, c.StyleOn(theme.TextMuted, theme.Dialog)
	if v.copied {
		footer = c.Icons().Padded(icons.Check) + "Copied to the clipboard"
		st.FG = c.Style(theme.GutterInfo).FG
	}
	c.TextTruncated(1, h-2, w-2, footer, st)
	v.buttons.Draw(c.Sub(draw.Rect{X: 1, Y: h - 1, W: w - 2, H: 1}), focused)
}
