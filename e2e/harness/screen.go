package harness

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func VaultWith(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	WriteTree(t, dir, files)
	return dir
}

func WriteTree(t testing.TB, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		WriteFile(t, filepath.Join(root, filepath.FromSlash(rel)), content)
	}
}

func Theme(id string) *theme.Theme { return theme.NewRegistry().GetOrDefault(id) }

func Color(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func Find(t testing.TB, s *rig.Screen, text string) (x, y int) {
	t.Helper()
	x, y, ok := s.Find(text)
	if !ok {
		t.Fatalf("%q is not on the screen:\n%s", text, s.Text())
	}
	return x, y
}

func ClickMenu(t testing.TB, tm *rig.Term, title string) {
	t.Helper()
	line := tm.Screen().Line(0)
	x := strings.Index(line, " "+title+" ")
	if x < 0 {
		t.Fatalf("menu %q is not in the menu bar %q", title, line)
	}
	tm.Click(len([]rune(line[:x]))+2, 0)
}

func ClickMenuItem(t testing.TB, tm *rig.Term, item string) {
	t.Helper()
	var at rig.Pos
	tm.WaitForFunc("a menu row "+item, func(s *rig.Screen) bool {
		found := false
		for _, p := range s.FindAll(item) {
			inMenu := false
			for dx := 1; dx <= 6 && p.X-dx >= 0; dx++ {
				ch := s.Cell(p.X-dx, p.Y).Content
				if ch == "│" {
					inMenu = dx >= 2
					break
				}
				if ch != " " && ch != "✓" && ch != "•" {
					break
				}
			}
			if inMenu && (!found || p.X > at.X) {
				at, found = p, true
			}
		}
		return found
	})
	tm.Click(at.X, at.Y)
}

func RunPalette(tm *rig.Term, query, label string) {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(query)
	tm.WaitFor(label)
	tm.Press("enter")
	tm.WaitGone("─ Command Palette ─")
}

func RunCommand(tm *rig.Term, title string) { RunPalette(tm, title, title) }

func GoToLine(tm *rig.Term, line string) {
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type(line)
	tm.Press("enter")
	tm.WaitGone("Go to Line")
}

func StatusLine(s *rig.Screen) string {
	_, rows := s.Size()
	return s.Line(rows - 1)
}

func WaitStatus(tm *rig.Term, text string) *rig.Screen {
	return tm.WaitForFunc("status bar shows "+text, func(s *rig.Screen) bool {
		return strings.Contains(StatusLine(s), text)
	})
}
