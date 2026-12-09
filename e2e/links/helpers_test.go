package links_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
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

var themeNamed = harness.Theme

var colorOf = harness.Color

var find = harness.Find

var clickMenu = harness.ClickMenu

func runPalette(tm *rig.Term, title string) {
	tm.Press("ctrl+k")
	tm.WaitFor("Command Palette")
	tm.Type(title)
	tm.WaitFor(title)
	tm.Press("enter")
	tm.WaitGone("Command Palette")
}

var gotoLine = harness.GoToLine

func containsText(haystack, needle string) bool { return strings.Contains(haystack, needle) }

func waitCell(tm *rig.Term, anchor string, offset int, what string, pred func(rig.Cell) bool) *rig.Screen {
	return tm.WaitForFunc(anchor+" to be "+what, func(s *rig.Screen) bool {
		x, y, ok := s.Find(anchor)
		return ok && pred(s.Cell(x+offset, y))
	})
}
