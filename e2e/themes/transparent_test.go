package themes

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const transparentDoc = "# Notes\n\nPlain body words here.\n\n```go\nfunc main() {}\n```\n"

func startTransparent(t *testing.T, on bool, themeID string, env ...string) *session {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.md")
	harness.WriteFile(t, path, transparentDoc)
	config := "[ui]\ntransparent_background = false\n"
	if on {
		config = "[ui]\ntransparent_background = true\n"
	}
	tm := harness.Start(t, harness.Launch{Dir: dir, Args: []string{"--theme", themeID, path}, Cols: 100, Rows: 30, Config: config, Env: env})
	tm.WaitFor("Plain body words")
	return &session{Term: tm, t: t, dir: dir, path: path}
}

func (s *session) bodyCell() (int, int) {
	x, y, ok := s.Screen().Find("Plain body words")
	if !ok {
		s.t.Fatal("body text not on screen")
	}
	return x + 30, y
}

func TestTransparentBackgroundClearsOnlyMainSurfaces(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"vikingers-dark", "cat-cafe-light"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			th := themeOf(t, id)
			s := startTransparent(t, true, id)
			x, y := s.bodyCell()
			s.ExpectCellBg(x, y, rig.DefaultColor)
			s.ExpectStyleAt("Plain body words", func(c rig.Cell) bool { return c.Bg == rig.DefaultColor && c.Fg == fgOf(th, theme.Text) })
			s.ExpectStyleAt("func main", func(c rig.Cell) bool { return c.Bg == rigColor(th.Style(theme.MDCodeBlock).BG) })
			s.Click(2, 0)
			s.ExpectText("Save As")
			s.ExpectStyleAt("Save As", func(c rig.Cell) bool { return c.Bg != rig.DefaultColor })
			s.Press("esc")

			off := startTransparent(t, false, id)
			ox, oy := off.bodyCell()
			off.ExpectCellBg(ox, oy, rigColor(th.Style(theme.EditorBG).BG))
		})
	}
}

func TestTransparentBackgroundFollowsTheDarkLightToggleAndLowColour(t *testing.T) {
	t.Parallel()
	s := startTransparent(t, true, "nobark-dark")
	x, y := s.bodyCell()
	s.ExpectCellBg(x, y, rig.DefaultColor)
	s.Press("f9")
	s.ExpectStyleAt("Plain body words", func(c rig.Cell) bool { return c.Fg == fgOf(themeOf(t, "nobark-light"), theme.Text) })
	s.ExpectCellBg(x, y, rig.DefaultColor)

	for _, term := range []string{"xterm-256color", "xterm"} {
		low := startTransparent(t, true, "nobark-dark", "COLORTERM=", "TERM="+term)
		lx, ly := low.bodyCell()
		low.ExpectCellBg(lx, ly, rig.DefaultColor)
		low.ExpectStyleAt("func main", func(c rig.Cell) bool { return c.Bg != rig.DefaultColor })
	}

	mono := startTransparent(t, true, "nobark-dark", "NO_COLOR=1")
	mono.WaitFor("Plain body words")
}

func TestThemeStudioPreviewTogglesTransparency(t *testing.T) {
	t.Parallel()
	th := themeOf(t, "vikingers-dark")
	s := startTransparent(t, false, "vikingers-dark")
	s.palette("theme: open studio", "Theme: Open Studio")
	s.WaitFor("Preview: Vikingers Dark")
	s.ExpectText("F7 transparent: off")
	sample := "A list item with a footnote"
	s.ExpectStyleAt(sample, func(c rig.Cell) bool { return c.Bg == rigColor(th.Style(theme.EditorBG).BG) })
	s.Press("f7")
	s.WaitFor("F7 transparent: on")
	s.ExpectStyleAt(sample, func(c rig.Cell) bool { return c.Bg == rig.DefaultColor })
	s.ExpectStyleAt("Preview: Vikingers Dark", func(c rig.Cell) bool { return c.Bg != rig.DefaultColor })
	s.WaitForFunc("the setting is saved", func(*rig.Screen) bool {
		return strings.Contains(harness.ReadFile(t, filepath.Join(s.Home(), ".config", "mdo", "config.toml")), "transparent_background = true")
	})
	s.Press("f7")
	s.ExpectStyleAt(sample, func(c rig.Cell) bool { return c.Bg == rigColor(th.Style(theme.EditorBG).BG) })
}
