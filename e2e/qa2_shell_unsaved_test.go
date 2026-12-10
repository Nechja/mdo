package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func qa2Dirty(t *testing.T, l launch, names ...string) (*rig.Term, string) {
	t.Helper()
	files := map[string]string{}
	for _, n := range names {
		files[n] = strings.TrimSuffix(n, ".md") + " body\n"
	}
	dir := vaultWith(t, files)
	l.dir, l.args = dir, names
	l.config += autosaveOff
	tm := start(t, l)
	tm.WaitFor(strings.TrimSuffix(names[len(names)-1], ".md") + " body")
	for i, n := range names {
		tm.Press("alt+" + itoa(i+1))
		expectActive(tm, n, strings.TrimSuffix(n, ".md")+" body")
		tm.Type("X")
		rowContains(tm, tabRow, n+" "+dirtyGlyph)
	}
	return tm, dir
}

func qa2RunCommand(tm *rig.Term, title string) {
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type(title)
	tm.WaitForFunc("the palette to offer "+title, func(s *rig.Screen) bool {
		x, y, ok := s.Find(title)
		return ok && x > 0 && !strings.Contains(s.Line(y), palettePrompt)
	})
	tm.Press("enter")
}

func TestQA2QuitWithSeveralDirtyTabsAsksOnceAndCancelIsTheDefault(t *testing.T) {
	t.Parallel()
	tm, dir := qa2Dirty(t, launch{}, "a.md", "b.md", "c.md")
	tm.Press("ctrl+q")
	s := tm.WaitFor("Save them before quitting?")
	for _, want := range []string{"3 files have unsaved changes", "  a.md", "  b.md", "  c.md", "Save All", "Review Each", "Don't Save", "Cancel"} {
		if !s.Contains(want) {
			t.Fatalf("the quit dialog lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Press("enter")
	tm.WaitGone("Save them before quitting?")
	expectTabs(tm, "a.md", "b.md", "c.md")
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	tm.Type("s")
	expectExit(t, tm, 0)
	for _, n := range []string{"a", "b", "c"} {
		expectFile(t, filepath.Join(dir, n+".md"), "X"+n+" body\n")
	}
}

func TestQA2QuitDontSaveWithTheMouseLeavesFilesUntouched(t *testing.T) {
	t.Parallel()
	tm, dir := qa2Dirty(t, launch{cols: 60, rows: 16}, "a.md", "b.md")
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	x, y := buttonX(t, tm, "Don't Save")
	tm.Click(x+len("Don't Save")-1, y)
	expectExit(t, tm, 0)
	expectFile(t, filepath.Join(dir, "a.md"), "a body\n")
	expectFile(t, filepath.Join(dir, "b.md"), "b body\n")
}

func TestQA2QuitSaveAllWithAnUntitledDocumentAsksForItsNameAndCancelAborts(t *testing.T) {
	t.Parallel()
	tm, dir := qa2Dirty(t, launch{}, "a.md")
	tm.Press("ctrl+n")
	tm.WaitForFunc("an untitled tab", func(s *rig.Screen) bool { return strings.Contains(s.Line(tabRow), "Untitled") })
	tm.Type("fresh words")
	tm.WaitFor("fresh words")
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	tm.Type("s")
	tm.WaitFor("Save As")
	tm.Press("esc")
	tm.WaitGone("Save As")
	tm.ExpectText("fresh words")
	expectFile(t, filepath.Join(dir, "a.md"), "Xa body\n")
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	tm.Press("alt+1")
	expectActive(tm, "a.md", "Xa body")
	tm.Type("Y")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	tm.Type("s")
	tm.WaitFor("Save As")
	tm.Press("ctrl+a")
	tm.Type("fresh.md")
	tm.Press("enter")
	expectExit(t, tm, 0)
	expectFile(t, filepath.Join(dir, "a.md"), "XYa body\n")
	expectFile(t, filepath.Join(dir, "fresh.md"), "fresh words\n")
}

func TestQA2CloseAllTabsAsksOnceForEveryDirtyTab(t *testing.T) {
	t.Parallel()
	tm, dir := qa2Dirty(t, launch{}, "a.md", "b.md")
	tm.Press("ctrl+o")
	tm.WaitFor("Open File")
	tm.Type("Roadmap.md")
	tm.Press("enter")
	expectTabs(tm, "a.md", "b.md", "Roadmap.md")
	qa2RunCommand(tm, "Close All Tabs")
	s := tm.WaitFor("Save them before closing?")
	if s.Contains("Roadmap.md\n") || strings.Contains(s.Text(), "  Roadmap.md") {
		t.Fatalf("a clean tab is listed as unsaved:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Save them before closing?")
	expectTabs(tm, "a.md", "b.md", "Roadmap.md")
	qa2RunCommand(tm, "Close All Tabs")
	tm.WaitFor("Save them before closing?")
	x, y := buttonX(t, tm, "Save All")
	tm.Click(x, y)
	expectTabs(tm, "Welcome")
	expectFile(t, filepath.Join(dir, "a.md"), "Xa body\n")
	expectFile(t, filepath.Join(dir, "b.md"), "Xb body\n")
	quit(t, tm)
}

func TestQA2UnsavedListIsCappedWithACount(t *testing.T) {
	t.Parallel()
	var names []string
	for i := range 9 {
		names = append(names, "n"+itoa(i+1)+".md")
	}
	tm, _ := qa2Dirty(t, launch{cols: 140}, names...)
	tm.Press("ctrl+q")
	s := tm.WaitFor("Save them before quitting?")
	if !s.Contains("9 files have unsaved changes") || !s.Contains("and 1 more") || s.Contains("  n9.md") {
		t.Fatalf("want 8 names and a count of the rest:\n%s", s.Text())
	}
	tm.ClickText(dontSave)
	expectExit(t, tm, 0)
}
