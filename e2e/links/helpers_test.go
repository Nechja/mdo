package links_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const binary = "./cmd/mdo"

const (
	darkTheme  = "trans-dark"
	lightTheme = "lesbian-light"
)

func linksVault(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	harness.CopyTree(t, filepath.Join("testdata", "vault"), dir)
	return dir
}

func start(t testing.TB, l harness.Launch) *rig.Term {
	t.Helper()
	l.Cmd = binary
	if l.Dir == "" && !l.Empty {
		l.Dir = linksVault(t)
	}
	return harness.Start(t, l)
}

func openNote(t testing.TB, l harness.Launch, note, marker string) *rig.Term {
	t.Helper()
	l.Args = append([]string{"."}, note)
	tm := start(t, l)
	tm.WaitFor(marker)
	return tm
}

func themed(id string) string { return "theme = \"" + id + "\"\n[ui]\n" }

func bare(id string) string { return themed(id) + "[sidebar]\nvisible = false\n" }

func themeNamed(id string) *theme.Theme { return theme.NewRegistry().GetOrDefault(id) }

func colorOf(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func find(t testing.TB, s *rig.Screen, text string) (x, y int) {
	t.Helper()
	x, y, ok := s.Find(text)
	if !ok {
		t.Fatalf("%q is not on the screen:\n%s", text, s.Text())
	}
	return x, y
}

func clickMenu(t testing.TB, tm *rig.Term, title string) {
	t.Helper()
	line := tm.Screen().Line(0)
	at := strings.Index(line, " "+title+" ")
	if at < 0 {
		t.Fatalf("menu %q is not in the menu bar %q", title, line)
	}
	tm.Click(len([]rune(line[:at]))+2, 0)
}

func runPalette(tm *rig.Term, title string) {
	tm.Press("ctrl+k")
	tm.WaitFor("Command Palette")
	tm.Type(title)
	tm.WaitFor(title)
	tm.Press("enter")
	tm.WaitGone("Command Palette")
}

func gotoLine(tm *rig.Term, line string) {
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type(line)
	tm.Press("enter")
	tm.WaitGone("Go to Line")
}

func containsText(haystack, needle string) bool { return strings.Contains(haystack, needle) }

func waitCell(tm *rig.Term, anchor string, offset int, what string, pred func(rig.Cell) bool) *rig.Screen {
	return tm.WaitForFunc(anchor+" to be "+what, func(s *rig.Screen) bool {
		x, y, ok := s.Find(anchor)
		return ok && pred(s.Cell(x+offset, y))
	})
}
