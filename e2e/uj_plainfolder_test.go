package e2e

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func menuText(t *testing.T, tm *rig.Term, title, last string) string {
	t.Helper()
	harness.ClickMenu(t, tm, title)
	s := tm.WaitFor(last)
	tm.Press("esc")
	tm.WaitGone(last)
	return strings.Join(menuRows(t, s), "\n")
}

func TestUJPlainNotesFolderHidesDeveloperItems(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/notes.md", "# Notes\n\nShopping list.\n")
	tm := start(t, launch{dir: dir, args: []string{"notes.md"}, cols: 140, rows: 40})
	tm.WaitFor("Shopping list.")
	for _, dev := range []string{"Language Server", "Trust This Project"} {
		if menu := menuText(t, tm, "Tools", "Open Settings File"); strings.Contains(menu, dev) {
			t.Errorf("Tools menu in a notes folder lists %q:\n%s", dev, menu)
		}
	}
	if menu := menuText(t, tm, "Edit", "Paste"); strings.Contains(menu, "LF/CRLF") {
		t.Errorf("Edit menu in a notes folder lists line endings:\n%s", menu)
	}
	if line := statusLine(tm.Screen()); strings.Contains(line, "Markdown") {
		t.Errorf("status bar in a notes folder names the language: %q", line)
	}
}

func TestUJCodeProjectKeepsDeveloperItems(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/go.mod", "module demo\n")
	writeFile(t, dir+"/README.md", "# Demo\n\nBuild it.\n")
	tm := start(t, launch{dir: dir, args: []string{"README.md"}, cols: 140, rows: 40})
	tm.WaitFor("Build it.")
	if menu := menuText(t, tm, "Tools", "Open Settings File"); !strings.Contains(menu, "Restart Language Server") {
		t.Errorf("Tools menu in a code project lacks the language servers:\n%s", menu)
	}
	if menu := menuText(t, tm, "Edit", "Paste"); !strings.Contains(menu, "LF/CRLF") {
		t.Errorf("Edit menu in a code project lacks line endings:\n%s", menu)
	}
	tm.WaitForFunc("Markdown in the status bar", func(s *rig.Screen) bool { return strings.Contains(statusLine(s), "Markdown") })
}

func TestUJPlainNotesFolderShowsLineEndingsForAScript(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/notes.md", "# Notes\n")
	writeFile(t, dir+"/tidy.sh", "echo tidy\n")
	tm := start(t, launch{dir: dir, args: []string{"tidy.sh"}, cols: 140, rows: 40})
	tm.WaitFor("echo tidy")
	if menu := menuText(t, tm, "Edit", "Paste"); !strings.Contains(menu, "LF/CRLF") {
		t.Errorf("Edit menu for a script lacks line endings:\n%s", menu)
	}
}
