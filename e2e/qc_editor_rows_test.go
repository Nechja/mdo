package e2e

import (
	"path/filepath"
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
	_, crumbs, found := s.Find("│ Guides.txt")
	if !found {
		t.Fatalf("no breadcrumb row above the editor:\n%s", s.Text())
	}
	below := func(text string) int {
		for y := crumbs + 1; y < 30; y++ {
			if strings.Contains(s.Line(y), text) {
				return y
			}
		}
		return -1
	}
	top, inner := below("outer:"), below("inner:")
	if top != crumbs+1 || inner != top+1 || s.Contains("body 0 ") {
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
	s := tm.WaitFor("Apply refused as read-only: true")
	if !s.Contains("is read-only, so it cannot be changed") || s.Contains("Apply: the document is read-only") {
		t.Fatalf("a refused plugin edit should give the friendly status, not a raw error toast:\n%s", s.Text())
	}
	pluginRun(tm, "testplugin.open-revision")
	tm.WaitFor("# Revision 2")
	s = tm.WaitFor("Notes.md @ r2")
	if strings.Count(s.Line(1), "Notes.md @") != 1 {
		t.Fatalf("reopening the same key opened a second tab: %q", s.Line(1))
	}
	tm.Press("ctrl+w")
	tm.WaitGone("Notes.md @ r2")
	tm.ExpectNoText("Save changes")
	pluginRun(tm, "testplugin.open-revision")
	tm.WaitFor("# Revision 3")
	tm.Press("f12")
	tm.WaitFor("Save As")
	tm.Press("ctrl+a")
	tm.Type("kept/Rev3.md")
	tm.Press("enter")
	tm.WaitFor("Saved a copy of Notes.md @ r3 as kept/Rev3.md")
	expectFile(t, filepath.Join(tm.Dir(), "kept", "Rev3.md"), "# Revision 3\nold body\n")
	s = tm.WaitFor("Rev3.md")
	if !strings.Contains(s.Line(1), "Notes.md @ r3") {
		t.Fatalf("the revision tab should stay open beside the copy: %q", s.Line(1))
	}
	tm.Type("Z")
	tm.WaitFor("Z# Revision 3")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Rev3.md")
	expectFile(t, filepath.Join(tm.Dir(), "kept", "Rev3.md"), "Z# Revision 3\nold body\n")
	pluginRun(tm, "testplugin.open-revision")
	s = tm.WaitFor("Notes.md @ r4")
	if s.Contains("Z# Revision") {
		t.Fatalf("the revision view picked up the copy's edit:\n%s", s.Text())
	}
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

func TestReadOnlyHoldsAgainstListEditingReplaceAllAndSpellingFixes(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{config: "[plugins.mdedit]\nenabled = true\n[plugins.find]\nenabled = true\n[plugins.spell]\nenabled = true\n"})
	pluginRun(tm, "testplugin.toggle-read-only")
	refused := "Deco.md is read-only, so it cannot be changed"
	refusedOnly := func(what string) {
		t.Helper()
		s := tm.WaitFor(refused)
		for _, wrong := range []string{"Replaced", "the document is read-only", "Nothing to replace"} {
			if s.Contains(wrong) {
				t.Fatalf("%s on a read-only document reported %q:\n%s", what, wrong, s.Text())
			}
		}
	}
	clearStatus := func() {
		t.Helper()
		tm.Press("ctrl+s")
		tm.WaitFor("Saved Deco.md")
	}
	tm.Press("ctrl+end", "up", "end", "enter")
	refusedOnly("Enter on a list item")
	clearStatus()
	tm.Press("alt+up")
	refusedOnly("Moving a line")
	clearStatus()
	tm.Press("up", "up", "up", "up")
	tm.WaitFor("Ln 7,")
	tm.Press("tab")
	refusedOnly("Tab")
	tm.Press("ctrl+f")
	tm.WaitFor("Aa")
	tm.Type("teh")
	tm.WaitFor("1 of 2")
	tm.Press("ctrl+r")
	tm.WaitFor("Replace")
	tm.Type("the")
	clearStatus()
	tm.Press("alt+a")
	refusedOnly("Replace All")
	tm.Press("esc")
	tm.WaitGone("1 of 2")
	s := tm.ExpectText("teh first")
	x, y, _ := s.Find("teh first")
	tm.Click(x+1, y)
	tm.WaitFor("Col 10")
	clearStatus()
	tm.Press("alt+j")
	tm.WaitFor("Add to Dictionary")
	tm.Press("enter")
	tm.WaitGone("Add to Dictionary")
	refusedOnly("A spelling fix")
	s = tm.ExpectText("This is teh first line with teh typo.")
	if strings.Count(s.Text(), "- item one") != 1 || s.Contains("  - item one") {
		t.Fatalf("the list item moved, indented or was duplicated:\n%s", s.Text())
	}
	clearStatus()
	expectFile(t, filepath.Join(tm.Dir(), "Deco.md"), decoratedNote)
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
	_, textY, _ := s.Find("1 outer:")
	x, _, _ := s.Find("› outer:")
	tm.Click(x+2, crumbY)
	tm.WaitFor("Ln 1, Col 1")
	s = tm.WaitGone("› outer:")
	if _, y, _ := s.Find("1 outer:"); y != textY {
		t.Fatalf("the text moved when the provider stopped returning crumbs:\n%s", s.Text())
	}
	tm.Press("alt+1")
	s = tm.WaitFor("# Prose")
	if _, y, _ := s.Find("# Prose"); y != crumbY {
		t.Fatalf("a document without breadcrumbs lost its first row to the slot:\n%s", s.Text())
	}
	quit(t, tm)
}

func TestPluginsSeeTheColourDepthActuallyRendered(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		env     []string
		want    string
		changed bool
	}{
		{"truecolor", nil, "colour depth true mono false", false},
		{"256", []string{"COLORTERM="}, "colour depth 256 mono false", true},
		{"no colour", []string{"NO_COLOR=1"}, "mono true", false},
		{"dumb", []string{"TERM=dumb", "COLORTERM="}, "mono true", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tm := pluginDecorated(t, launch{env: c.env})
			pluginRun(tm, "testplugin.color-depth")
			tm.WaitFor(c.want)
			pluginEvents(tm)
			if s := tm.ExpectText("Events"); s.Contains("theme rainbow-dark") != c.changed {
				t.Fatalf("a theme event should come with a colour depth change (%v):\n%s", c.changed, s.Text())
			}
			quit(t, tm)
		})
	}
}

func TestPluginPostsRunInTheOrderTheyWereMade(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	pluginRun(tm, "testplugin.post-order")
	tm.WaitFor("500 posts arrived in order: true")
	quit(t, tm)
}
