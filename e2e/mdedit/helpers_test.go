package mdedit_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	binary    = "./cmd/mdo"
	darkTheme = "rainbow-dark"
	docName   = "doc.md"
)

type editor struct {
	*rig.Term
	t     testing.TB
	x, y  int
	dir   string
	path  string
	theme *theme.Theme
}

func open(t testing.TB, content string, l harness.Launch) *editor {
	t.Helper()
	return openIn(t, t.TempDir(), content, l)
}

func openIn(t testing.TB, dir, content string, l harness.Launch) *editor {
	t.Helper()
	path := filepath.Join(dir, docName)
	harness.WriteFile(t, path, content)
	themeID := darkTheme
	for i, arg := range l.Args {
		if arg == "--theme" && i+1 < len(l.Args) {
			themeID = l.Args[i+1]
		}
	}
	l.Dir, l.Cmd = dir, binary
	if themeID == darkTheme {
		l.Args = append([]string{"--theme", darkTheme}, l.Args...)
	}
	l.Args = append(l.Args, docName)
	tm := harness.Start(t, l)
	scr := tm.WaitForFunc("the editor cursor at the start of the document", func(s *rig.Screen) bool {
		return s.CursorVisible && s.Contains("Ln 1, Col 1")
	})
	return &editor{
		Term: tm, t: t, x: scr.Cursor.X, y: scr.Cursor.Y, dir: dir, path: path,
		theme: theme.NewRegistry().GetOrDefault(themeID),
	}
}

func (e *editor) fg(role theme.Role) rig.Color { return colorOf(e.theme.Style(role).FG) }

func (e *editor) bg(role theme.Role) rig.Color { return colorOf(e.theme.Style(role).BG) }

func colorOf(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func (e *editor) textOf(s *rig.Screen, y int) string {
	cols, _ := s.Size()
	return strings.TrimRight(s.Region(e.x, e.y+y, cols-e.x-1, 1).Line(0), " ")
}

func (e *editor) rowsOf(s *rig.Screen, count int) []string {
	rows := make([]string, count)
	for y := range rows {
		rows[y] = e.textOf(s, y)
	}
	return rows
}

func (e *editor) expectRows(want ...string) *rig.Screen {
	e.t.Helper()
	got := func(s *rig.Screen) string { return strings.Join(e.rowsOf(s, len(want)), "\n") }
	wanted := strings.Join(want, "\n")
	return e.WaitForFunc(fmt.Sprintf("the document to read\n%s\nbut it reads\n%s", wanted, got(e.Screen())), func(s *rig.Screen) bool {
		return got(s) == wanted
	})
}

func (e *editor) expectRow(y int, want string) *rig.Screen {
	e.t.Helper()
	return e.WaitForFunc(fmt.Sprintf("editor row %d to be %q (it is %q)", y, want, e.textOf(e.Screen(), y)), func(s *rig.Screen) bool {
		return e.textOf(s, y) == want
	})
}

func (e *editor) at(line, col int) *rig.Screen {
	e.t.Helper()
	return e.ExpectText(fmt.Sprintf("Ln %d, Col %d", line, col))
}

func (e *editor) cursor(col, row int) *rig.Screen {
	e.t.Helper()
	return e.ExpectCursorAt(e.x+col, e.y+row)
}

func (e *editor) selected(summary string) *rig.Screen {
	e.t.Helper()
	return e.ExpectText(summary + " selected")
}

func (e *editor) goTo(line, col int) {
	e.t.Helper()
	e.Press("ctrl+g")
	e.WaitFor("Go to Line")
	e.Type(fmt.Sprintf("%d:%d", line, col))
	e.Press("enter")
	e.WaitGone("Go to Line")
	e.at(line, col)
}

func (e *editor) save() string {
	e.t.Helper()
	e.Press("ctrl+s", "f1")
	e.WaitFor("Type a command")
	e.Press("esc")
	e.WaitGone("Command Palette")
	e.ExpectTitle(docName + " — MDO")
	return harness.ReadFile(e.t, e.path)
}

func (e *editor) expectSaved(want string) {
	e.t.Helper()
	if got := e.save(); got != want {
		e.t.Fatalf("file on disk is\n%q\nwant\n%q", got, want)
	}
}

func (e *editor) palette(title string) {
	e.t.Helper()
	e.Press("f1")
	e.WaitFor("Type a command")
	e.Type(title)
	e.WaitForFunc("the palette to list "+title, func(s *rig.Screen) bool { return strings.Count(s.Text(), title) >= 2 || s.Contains(": "+title) })
	e.Press("enter")
	e.WaitGone("Command Palette")
}

func (e *editor) openMenu(title string) {
	e.t.Helper()
	bar := e.Screen().Line(0)
	x := strings.Index(bar, " "+title+" ")
	if x < 0 {
		e.t.Fatalf("menu %q is not in the menu bar %q", title, bar)
	}
	e.Click(len([]rune(bar[:x]))+2, 0)
}

func (e *editor) clickLast(text string) {
	e.t.Helper()
	e.WaitFor(text)
	positions := e.Screen().FindAll(text)
	last := positions[len(positions)-1]
	e.Click(last.X+1, last.Y)
}

func (e *editor) appearing(text string, act func()) rig.Pos {
	e.t.Helper()
	before := e.Screen().FindAll(text)
	fresh := func(s *rig.Screen) (rig.Pos, bool) {
		found := s.FindAll(text)
		for i := len(found) - 1; i >= 0; i-- {
			if !slices.Contains(before, found[i]) {
				return found[i], true
			}
		}
		return rig.Pos{}, false
	}
	act()
	scr := e.WaitForFunc("menu item "+text+" to appear", func(s *rig.Screen) bool {
		_, ok := fresh(s)
		return ok
	})
	at, _ := fresh(scr)
	return at
}

func (e *editor) through(act func(), items ...string) {
	e.t.Helper()
	for _, item := range items {
		at := e.appearing(item, act)
		act = func() { e.Click(at.X+1, at.Y) }
	}
	act()
}

func (e *editor) menu(title string, items ...string) {
	e.t.Helper()
	e.through(func() { e.openMenu(title) }, items...)
}

func (e *editor) contextMenu(col, row int, items ...string) {
	e.t.Helper()
	if len(items) == 0 {
		e.RightClick(e.x+col, e.y+row)
		e.WaitFor("Paste")
		return
	}
	e.through(func() { e.RightClick(e.x+col, e.y+row) }, items...)
}

func (e *editor) quit() {
	e.t.Helper()
	harness.Quit(e.t, e.Term)
}

func (e *editor) discard() {
	e.t.Helper()
	e.Close()
}
