package e2e

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestPluginBlocksSitUnderTheirLineTakeClicksAndAreSkippedByTheCursor(t *testing.T) {
	t.Parallel()
	dir := pluginVault(t, map[string]string{"Blocks.md": "first line\nBLOCK: chart\nthird line\nfourth line\n"})
	tm := startPlugin(t, launch{dir: dir, args: []string{"Blocks.md"}})
	s := tm.WaitFor("preview row 1")
	_, blockY, _ := s.Find("BLOCK: chart")
	_, row0, _ := s.Find("preview row 0")
	_, row1, _ := s.Find("preview row 1")
	_, third, _ := s.Find("third line")
	if row0 != blockY+1 || row1 != blockY+2 || third != blockY+3 {
		t.Fatalf("the block is not between its line and the next:\n%s", s.Text())
	}
	tm.Press("down")
	tm.WaitFor("Ln 2, Col 1")
	tm.Press("down")
	tm.WaitFor("Ln 3, Col 1")
	tm.Press("up")
	tm.WaitFor("Ln 2, Col 1")
	x, y, _ := s.Find("preview row 1")
	tm.Click(x+2, y)
	tm.WaitFor("block clicked row 1")
	tm.ExpectText("Ln 2, Col 1")
	quit(t, tm)
}

const foldNote = "# Alpha\nalpha body one\nalpha body two\n\n## Alpha Sub\nsub body\n\n# Beta\nbeta body\n"

func foldsIn(t *testing.T, keyboard rig.Keyboard) *rig.Term {
	t.Helper()
	dir := vaultWith(t, map[string]string{"Folds.md": foldNote})
	tm := start(t, launch{dir: dir, args: []string{"Folds.md"}, keyboard: keyboard})
	tm.WaitFor("beta body")
	tm.Press("down")
	tm.WaitFor("Ln 2, Col 1")
	return tm
}

func TestFoldingAMarkdownSectionWithTheKeyboard(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		keyboard     rig.Keyboard
		fold, unfold string
	}{
		"kitty":  {rig.KeyboardKitty, "ctrl+{", "ctrl+}"},
		"legacy": {rig.KeyboardLegacy, "alt+{", "alt+}"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tm := foldsIn(t, c.keyboard)
			tm.Press(c.fold)
			s := tm.WaitFor("5 lines")
			if s.Contains("alpha body one") || s.Contains("sub body") || !s.Contains("# Beta") {
				t.Fatalf("the Alpha section did not fold:\n%s", s.Text())
			}
			tm.ExpectText("Ln 1, Col 8")
			tm.Press("down")
			tm.WaitFor("Ln 7, Col 1")
			tm.Press("up", c.unfold)
			tm.WaitFor("alpha body one")
			tm.ExpectNoText("5 lines")
			quit(t, tm)
		})
	}
}

func TestFoldAllFromThePaletteAndFoldsSurviveARestart(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"Folds.md": foldNote})
	tm := start(t, launch{home: home, dir: dir, args: []string{"Folds.md"}})
	tm.WaitFor("beta body")
	tm.Press("f1")
	tm.Type("Fold All")
	tm.WaitFor("Editor: Fold All")
	tm.Press("enter")
	tm.WaitGone("beta body")
	s := tm.ExpectText("# Beta")
	if s.Contains("alpha body one") || s.Contains("## Alpha Sub") {
		t.Fatalf("Fold All left sections open:\n%s", s.Text())
	}
	quit(t, tm)

	tm = start(t, launch{home: home, dir: dir})
	tm.WaitFor("# Beta")
	s = tm.ExpectText("5 lines")
	if s.Contains("alpha body one") || s.Contains("beta body") {
		t.Fatalf("the folds were not restored:\n%s", s.Text())
	}
	tm.Press("f1")
	tm.Type("Unfold All")
	tm.WaitFor("Editor: Unfold All")
	tm.Press("enter")
	tm.WaitFor("beta body")
	tm.ExpectText("sub body")
	quit(t, tm)
}

func TestClickingTheFoldChevronInTheGutter(t *testing.T) {
	t.Parallel()
	tm := foldsIn(t, rig.KeyboardLegacy)
	s := tm.Screen()
	_, y, _ := s.Find("# Alpha")
	x, _, _ := s.Find("# Alpha")
	tm.MouseMove(x-1, y)
	s = tm.WaitForFunc("an expanded chevron on hover", func(s *rig.Screen) bool {
		return strings.Contains(s.Line(y), "⌄# Alpha")
	})
	tm.Click(x-1, y)
	tm.WaitFor("5 lines")
	s = tm.WaitForFunc("a collapsed chevron", func(s *rig.Screen) bool { return strings.Contains(s.Line(y), "›# Alpha") })
	tm.Click(x-1, y)
	tm.WaitFor("alpha body one")
	quit(t, tm)
}

func guidesNote() string {
	lines := []string{"outer:", "    inner:"}
	for i := 0; i < 40; i++ {
		lines = append(lines, "        body "+itoa(i)+" "+strings.Repeat("wide ", 30)+"END"+itoa(i))
	}
	return strings.Join(append(lines, "    tail", "done"), "\n") + "\n"
}

func TestPluginDocumentOptionsTurnOffWrapAndShowGuidesAndStickyHeaders(t *testing.T) {
	t.Parallel()
	dir := pluginVault(t, map[string]string{"Guides.txt": guidesNote(), "Prose.md": "# Prose\n\n" + strings.Repeat("wrapped words ", 30) + "TAIL\n"})
	tm := startPlugin(t, launch{dir: dir, args: []string{"Prose.md", "Guides.txt"}, cols: 120, rows: 30})
	s := tm.WaitFor("body 0")
	if s.Contains("END0") {
		t.Fatalf("a no-wrap document wrapped its long line:\n%s", s.Text())
	}
	_, y, _ := s.Find("body 0")
	x, _, _ := s.Find("inner:")
	if got := s.Region(x-4, y, 5, 1).Line(0); got != "│   │" {
		t.Fatalf("indent guides on the body row = %q\n%s", got, s.Text())
	}
	tm.Press("pgdn", "pgdn")
	tm.WaitGone("body 0 wide")
	s = tm.WaitFor("body 30")
	_, top, _ := s.Find("outer:")
	_, inner, _ := s.Find("inner:")
	if inner != top+1 || s.Contains("body 0 ") {
		t.Fatalf("no sticky headers after scrolling:\n%s", s.Text())
	}
	tm.Click(x+1, inner)
	tm.WaitFor("Ln 2, Col 1")
	tm.Press("alt+1")
	s = tm.WaitFor("TAIL")
	if strings.Contains(s.Text(), "│   │") {
		t.Fatalf("guides leaked into a prose document:\n%s", s.Text())
	}
	quit(t, tm)
}

func TestPluginVirtualDocumentsAreReadOnlyViewsThatNeverAskToSave(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	pluginRun(tm, "testplugin.open-revision")
	tm.WaitFor("virtual key test:revision")
	tm.WaitFor("Notes.md @ r1")
	tm.WaitFor("# Revision 1")
	tm.Type("typed")
	tm.WaitFor("Notes.md @ r1 is read-only, so it cannot be changed")
	tm.ExpectNoText("typed")
	tm.Press("ctrl+s")
	tm.WaitFor("Notes.md @ r1 is a read-only view and has nothing to save")
	pluginRun(tm, "testplugin.apply-edit")
	tm.WaitFor("Apply: the document is read-only")
	pluginRun(tm, "testplugin.open-revision")
	tm.WaitFor("# Revision 2")
	s := tm.WaitFor("Notes.md @ r2")
	if strings.Count(s.Line(1), "Notes.md @") != 1 {
		t.Fatalf("reopening the same key opened a second tab: %q", s.Line(1))
	}
	tm.Press("ctrl+w")
	tm.WaitGone("Notes.md @ r2")
	tm.ExpectNoText("Save changes")
	pluginRun(tm, "testplugin.open-revision")
	tm.WaitFor("# Revision 3")
	quit(t, tm)
}

func TestPluginsCanMakeADocumentReadOnly(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	pluginRun(tm, "testplugin.toggle-read-only")
	tm.Type("Z")
	tm.WaitFor("Deco.md is read-only, so it cannot be changed")
	tm.Paste("pasted")
	tm.Press("ctrl+z")
	s := tm.ExpectText("# Decorations")
	if s.Contains("Z# Decorations") || s.Contains("pasted") {
		t.Fatalf("a read-only document changed:\n%s", s.Text())
	}
	pluginRun(tm, "testplugin.toggle-read-only")
	tm.Type("Z")
	tm.WaitFor("Z# Decorations")
	tm.Press("ctrl+z")
	tm.WaitGone("Z# Decorations")
	quit(t, tm)
}

func TestALongHoverIsTallAndScrollsWithTheWheelAndPageKeys(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{rows: 40})
	pluginRun(tm, "testplugin.long-hover")
	s := tm.WaitFor("hover line 1")
	if !s.Contains("hover line 20") || s.Contains("hover line 60") {
		t.Fatalf("the long hover is not tall, or not clipped:\n%s", s.Text())
	}
	x, y, _ := s.Find("hover line 3")
	tm.Wheel(x, y, 3)
	tm.WaitGone("hover line 1 ")
	tm.WaitFor("hover line 10")
	tm.Press("pgdn", "pgdn", "pgdn")
	tm.WaitFor("hover line 60")
	tm.Press("pgup", "pgup", "pgup", "pgup")
	tm.WaitFor("Long")
	tm.WaitFor("hover line 1")
	tm.Press("esc")
	tm.WaitGone("hover line 1")
	quit(t, tm)
}

func TestQuickOpenSkipsGitignoredFiles(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		".gitignore": "build/\n*.tmp.md\n", "note.md": "note\n", "build/generated.md": "gen\n", "scratch.tmp.md": "tmp\n", "kept.md": "kept\n",
	})
	tm := start(t, launch{dir: dir, args: []string{"note.md"}})
	tm.WaitFor("note")
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.WaitFor("kept.md")
	tm.ExpectNoText("generated.md")
	tm.ExpectNoText("scratch.tmp.md")
	tm.Type("generated")
	tm.WaitFor("No matching files")
	tm.Press("esc")
	quit(t, tm)
}

func TestPluginBreadcrumbsAppearOnlyWhenProvidedAndJumpWhenClicked(t *testing.T) {
	t.Parallel()
	dir := pluginVault(t, map[string]string{"Guides.txt": guidesNote(), "Prose.md": "# Prose\n"})
	tm := startPlugin(t, launch{dir: dir, args: []string{"Prose.md", "Guides.txt"}, cols: 120})
	s := tm.WaitFor("body 0")
	tm.Press("down", "down", "down")
	s = tm.WaitFor("Guides.txt › outer: › inner:")
	_, crumbY, _ := s.Find("Guides.txt › outer:")
	if _, first, _ := s.Find("1 outer:"); first != crumbY+1 {
		t.Fatalf("the breadcrumb row is not above the text:\n%s", s.Text())
	}
	x, _, _ := s.Find("› outer:")
	tm.Click(x+2, crumbY)
	tm.WaitFor("Ln 1, Col 1")
	tm.WaitGone("› outer:")
	tm.Press("alt+1")
	s = tm.WaitFor("# Prose")
	if _, y, _ := s.Find("# Prose"); y != crumbY {
		t.Fatalf("a document without breadcrumbs lost its first row to the slot:\n%s", s.Text())
	}
	quit(t, tm)
}
