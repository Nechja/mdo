package find_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	binary     = "./cmd/mdo"
	darkTheme  = "trans-dark"
	lightTheme = "rainbow-light"
	noteName   = "Find.md"
	barMarker  = "Aa"
	note       = "# Find Me\n\nThe quick brown fox jumps over the lazy dog.\nA fox is not a Fox, but foxes are foxy.\n\n## Second\n\nfox at the start, and a fox at the end: fox\nNothing to see on this line.\nThe last fox.\n"
)

type findRig struct {
	*rig.Term
	t     testing.TB
	path  string
	x, y  int
	theme *theme.Theme
}

type setup struct {
	harness.Launch
	theme string
}

func open(t testing.TB, content string, s setup) *findRig {
	t.Helper()
	l := s.Launch
	if s.theme == "" {
		s.theme = darkTheme
	}
	if l.Dir == "" {
		l.Dir = t.TempDir()
	}
	path := filepath.Join(l.Dir, noteName)
	harness.WriteFile(t, path, content)
	l.Args = append([]string{"--theme", s.theme, noteName}, l.Args...)
	l.Cmd = binary
	tm := harness.Start(t, l)
	scr := tm.WaitForFunc("the editor cursor at the start of the document", func(s *rig.Screen) bool {
		return s.CursorVisible && s.Contains("Ln 1, Col 1")
	})
	return &findRig{Term: tm, t: t, path: path, x: scr.Cursor.X, y: scr.Cursor.Y, theme: mustTheme(t, s.theme)}
}

func color(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func (f *findRig) bg(role theme.Role) rig.Color { return color(f.theme.Style(role).BG) }

func (f *findRig) fg(role theme.Role) rig.Color { return color(f.theme.Style(role).FG) }

func (f *findRig) saved() string {
	f.t.Helper()
	return harness.ReadFile(f.t, f.path)
}

func (f *findRig) save(want string) {
	f.t.Helper()
	f.Press("ctrl+s")
	onDisk := ""
	defer func() {
		if onDisk != want {
			f.t.Logf("on disk: %q", onDisk)
		}
	}()
	f.WaitForFunc("the file on disk to be "+fmt.Sprintf("%q", want), func(*rig.Screen) bool {
		onDisk = harness.ReadFile(f.t, f.path)
		return onDisk == want
	})
}

func (f *findRig) locate(s *rig.Screen, text string) (x, y int) {
	f.t.Helper()
	x, y, ok := s.Find(text)
	if !ok {
		f.t.Fatalf("%q is not on the screen:\n%s", text, s.Text())
	}
	return x, y
}

func (f *findRig) clickOn(text string) {
	f.t.Helper()
	x, y := f.locate(f.Screen(), text)
	f.Click(x, y)
}

func (f *findRig) openFind() *rig.Screen {
	f.t.Helper()
	f.Press("ctrl+f")
	return f.WaitFor(barMarker)
}

func (f *findRig) openReplace() *rig.Screen {
	f.t.Helper()
	f.Press("ctrl+r")
	return f.WaitFor("Replace")
}

func (f *findRig) search(query string) {
	f.t.Helper()
	f.openFind()
	f.Type(query)
}

func (f *findRig) barClosed() *rig.Screen {
	f.t.Helper()
	return f.WaitGone(barMarker)
}

func (f *findRig) cellBg(col, row int, role theme.Role) *rig.Screen {
	f.t.Helper()
	want := f.bg(role)
	return f.WaitForFunc(fmt.Sprintf("text cell (%d,%d) to have the %s background %v", col, row, role, want), func(s *rig.Screen) bool {
		return s.Cell(f.x+col, f.y+row).Bg.Near(want, 2)
	})
}

func (f *findRig) cellNotBg(col, row int, role theme.Role) *rig.Screen {
	f.t.Helper()
	unwanted := f.bg(role)
	return f.WaitForFunc(fmt.Sprintf("text cell (%d,%d) to lose the %s background", col, row, role), func(s *rig.Screen) bool {
		return !s.Cell(f.x+col, f.y+row).Bg.Near(unwanted, 2)
	})
}

func (f *findRig) span(row, from, to int, role theme.Role) {
	f.t.Helper()
	for col := from; col < to; col++ {
		f.cellBg(col, row, role)
	}
}

func (f *findRig) status(text string) *rig.Screen {
	f.t.Helper()
	return f.WaitForFunc("the status bar to show "+text, func(s *rig.Screen) bool {
		_, rows := s.Size()
		return strings.Contains(s.Line(rows-1), text)
	})
}

func (f *findRig) label(text string, pred func(rig.Cell) bool, what string) *rig.Screen {
	f.t.Helper()
	return f.WaitForFunc(fmt.Sprintf("%q in the bar to be %s", text, what), func(s *rig.Screen) bool {
		_, barY, ok := s.Find(barMarker)
		if !ok {
			return false
		}
		for _, hit := range s.FindAll(text) {
			if hit.Y == barY {
				return pred(s.Cell(hit.X, hit.Y))
			}
		}
		return false
	})
}

func (f *findRig) pressed(text string) *rig.Screen {
	f.t.Helper()
	want := f.bg(theme.StatusAccent)
	return f.label(text, func(c rig.Cell) bool { return c.Bg.Near(want, 2) }, "pressed")
}

func (f *findRig) released(text string) *rig.Screen {
	f.t.Helper()
	want := f.bg(theme.StatusAccent)
	return f.label(text, func(c rig.Cell) bool { return !c.Bg.Near(want, 2) }, "released")
}

func (f *findRig) cursorInField(value string) *rig.Screen {
	f.t.Helper()
	return f.WaitForFunc("the cursor to be in the field holding "+value, func(s *rig.Screen) bool {
		for _, at := range s.FindAll(value) {
			if s.CursorVisible && s.Cursor.Y == at.Y && s.Cursor.X >= at.X && s.Cursor.X <= at.X+len([]rune(value)) {
				return true
			}
		}
		return false
	})
}

func (f *findRig) runFromPalette(title string) {
	f.t.Helper()
	f.Press("f1")
	f.WaitFor("Type a command")
	f.Type(title)
	f.WaitFor(title)
	f.Press("enter")
	f.WaitGone("Type a command")
}

func (f *findRig) runFromMenu(title string) {
	f.t.Helper()
	bar := f.Screen().Line(0)
	at := strings.Index(bar, " Edit ")
	if at < 0 {
		f.t.Fatalf("no Edit menu in %q", bar)
	}
	f.Click(len([]rune(bar[:at]))+2, 0)
	f.WaitFor("Use Selection for Find")
	s := f.Screen()
	for _, hit := range s.FindAll(title) {
		if hit.Y > 0 && strings.Contains(s.Line(hit.Y), title+"  ") {
			f.Click(hit.X+1, hit.Y)
			f.WaitGone("Use Selection for Find")
			return
		}
	}
	f.t.Fatalf("no menu item %q:\n%s", title, s.Text())
}
