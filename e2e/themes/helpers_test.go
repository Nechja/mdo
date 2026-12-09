package themes

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

var registry = theme.NewRegistry()

func themeOf(t *testing.T, id string) *theme.Theme {
	t.Helper()
	th, ok := registry.Get(id)
	if !ok {
		t.Fatalf("no theme %q", id)
	}
	return th
}

func rigColor(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func fgOf(th *theme.Theme, r theme.Role) rig.Color { return rigColor(th.Style(r).FG) }

type session struct {
	*rig.Term
	t    *testing.T
	dir  string
	path string
}

func openFile(t *testing.T, name, content, themeID string, extra ...string) *session {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	harness.WriteFile(t, path, content)
	args := append([]string{"--theme", themeID}, extra...)
	tm := harness.Start(t, harness.Launch{Dir: dir, Args: append(args, path), Cols: 100, Rows: 30})
	return &session{Term: tm, t: t, dir: dir, path: path}
}

func (s *session) expectFg(text string, want rig.Color) {
	s.t.Helper()
	s.ExpectStyleAt(text, func(c rig.Cell) bool { return c.Content == " " || c.Fg == want })
}

func (s *session) statusLine() string {
	_, rows := s.Screen().Size()
	return s.Screen().Line(rows - 1)
}

func (s *session) expectStatus(text string) {
	s.t.Helper()
	s.WaitForFunc("status bar shows "+text, func(scr *rig.Screen) bool {
		_, rows := scr.Size()
		return strings.Contains(scr.Line(rows-1), text)
	})
}
