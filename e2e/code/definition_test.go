package code_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func expectStatus(t testing.TB, tm *rig.Term, want string) {
	t.Helper()
	tm.WaitForFunc("status bar shows "+want, func(s *rig.Screen) bool {
		return strings.Contains(statusLine(s), want)
	})
}

func activeTab(s *rig.Screen) string {
	return s.Line(1)
}

func TestF12JumpsAcrossPackagesAndAltArrowsWalkTheHistory(t *testing.T) {
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{})
	goTo(tm, 10, 17)
	tm.Press("f12")
	tm.WaitFor("func Open(path string) (*Store, error)")
	expectStatus(t, tm, "4 selected")
	expectStatus(t, tm, "Ln 13, Col 10")
	if strings.Contains(tm.Screen().Text(), `func Open() string`) {
		t.Fatal("jumped to web.Open although the call is store.Open")
	}
	tm.Press("alt+left")
	expectStatus(t, tm, "Ln 10, Col 17")
	tm.WaitFor(`s, _ := store.Open("db")`)
	tm.Press("alt+right")
	expectStatus(t, tm, "Ln 13, Col 10")
	tm.WaitFor("func Open(path string)")
	tm.Press("alt+left")
	expectStatus(t, tm, "Ln 10, Col 17")
	tm.Press("alt+left")
	expectStatus(t, tm, "No earlier location")
	expectStatus(t, tm, "Ln 10, Col 17")
}

func TestCtrlClickGoesToTheDefinitionInTheSameFile(t *testing.T) {
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{})
	s := tm.WaitFor("fmt.Println(total(s))")
	x, y, _ := s.Find("total(s))")
	tm.Click(x+2, y, rig.Ctrl)
	expectStatus(t, tm, "5 selected")
	expectStatus(t, tm, "Ln 15, Col 11")
	tm.Press("alt+left")
	expectStatus(t, tm, "Ln 1, Col 1")
}

func TestF12OnADefinitionListsItsReferences(t *testing.T) {
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{})
	goTo(tm, 15, 7)
	tm.Press("f12")
	tm.WaitFor("References to total")
	tm.WaitFor("2 references in 1 file (text search)")
}

func TestFindAllReferencesOpensAtTheChosenUse(t *testing.T) {
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{})
	goTo(tm, 11, 4)
	tm.Press("shift+f12")
	tm.WaitFor("References to Add")
	tm.WaitFor("2 references in 2 files")
	s := tm.WaitFor("func (s *Store) Add(name string, n int) {")
	if !s.Contains("main.go") || !s.Contains("store.go") {
		t.Fatalf("both files should be listed:\n%s", s.Text())
	}
	tm.Press("down", "down", "enter")
	tm.WaitFor("s.items[name] += n")
	expectStatus(t, tm, "Ln 9, Col 20")
	if !strings.Contains(activeTab(tm.Screen()), "store.go") {
		t.Fatalf("store.go should be open:\n%s", tm.Screen().Text())
	}
}

func TestPythonDefinitionCrossesModulesAndSkipsTheVirtualenv(t *testing.T) {
	tm := open(t, project(t, pyProject), "zoo/main.py", harness.Launch{})
	goTo(tm, 5, 12)
	tm.Press("f12")
	tm.WaitFor("def make_animal(name):")
	expectStatus(t, tm, "Ln 9, Col ")
	if tm.Screen().Contains("site.py") {
		t.Fatal("jumped into .venv")
	}
	tm.Press("alt+left")
	goTo(tm, 6, 16)
	tm.Press("f12")
	tm.WaitFor("def speak(self):")
	expectStatus(t, tm, "Ln 5, Col 14")
}

func TestAmbiguousDefinitionOffersAPickerWithPreview(t *testing.T) {
	tm := open(t, project(t, jsProject), "src/main.js", harness.Launch{})
	goTo(tm, 4, 14)
	tm.Press("f12")
	tm.WaitFor("Definitions of render (text search)")
	s := tm.WaitFor("src/text/label.js:1")
	if !s.Contains("src/draw/canvas.js:1") {
		t.Fatalf("both candidates should be offered:\n%s", s.Text())
	}
	tm.WaitFor("return scene.length;")
	tm.Type("label")
	tm.WaitGone("src/draw/canvas.js:1")
	tm.Press("enter")
	tm.WaitGone("Definitions of render")
	tm.WaitFor("return text.trim();")
	if !strings.Contains(activeTab(tm.Screen()), "label.js") {
		t.Fatalf("label.js should be the active tab:\n%s", tm.Screen().Text())
	}
}

func TestArrowFunctionConstIsFoundInTheSameFile(t *testing.T) {
	tm := open(t, project(t, jsProject), "src/main.js", harness.Launch{})
	goTo(tm, 7, 14)
	tm.Press("f12")
	expectStatus(t, tm, "3 selected")
	expectStatus(t, tm, "Ln 6, Col 17")
}

func TestPeekShowsTheDefinitionWithoutLeavingTheFile(t *testing.T) {
	tm := open(t, project(t, pyProject), "zoo/main.py", harness.Launch{})
	goTo(tm, 5, 12)
	tm.Press("alt+f12")
	s := tm.WaitFor("zoo/animals.py:9")
	if !s.Contains("def make_animal(name):") || !strings.Contains(activeTab(s), "main.py") || strings.Contains(activeTab(s), "animals.py") {
		t.Fatalf("peek should overlay the definition while main.py stays active:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("zoo/animals.py:9")
	expectStatus(t, tm, "Ln 5, Col 12")
	tm.Press("alt+f12")
	tm.WaitFor("zoo/animals.py:9")
	tm.Press("enter")
	tm.WaitGone("zoo/animals.py:9")
	expectStatus(t, tm, "Ln 9, Col ")
}

func TestNoSymbolUnderTheCursorSaysSo(t *testing.T) {
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{})
	goTo(tm, 2, 1)
	tm.Press("f12")
	expectStatus(t, tm, "No symbol under the cursor")
}

func TestF12StillSavesAsAndAltLeftMovesByWordInMarkdown(t *testing.T) {
	dir := project(t, map[string]string{"notes.md": "# Notes here\n"})
	tm := open(t, dir, "notes.md", harness.Launch{})
	tm.Press("end")
	expectStatus(t, tm, "Ln 1, Col 13")
	tm.Press("alt+left")
	expectStatus(t, tm, "Ln 1, Col 9")
	tm.Press("f12")
	tm.WaitFor("Save As")
}

func TestPeekShowsALongDefinitionWhole(t *testing.T) {
	var b strings.Builder
	b.WriteString("package long\n\nfunc Body() int {\n")
	for i := 0; i < 20; i++ {
		b.WriteString("\tv" + itoa(i) + " := " + itoa(i) + "\n")
	}
	b.WriteString("\treturn LASTLINE\n}\n")
	files := map[string]string{"go.mod": "module long\n", "long.go": b.String(), "use.go": "package long\n\nvar used = Body()\n"}
	tm := open(t, project(t, files), "use.go", harness.Launch{})
	goTo(tm, 3, 13)
	tm.Press("alt+f12")
	tm.WaitFor("long.go:3")
	s := tm.WaitFor("return LASTLINE")
	if !strings.Contains(activeTab(s), "use.go") {
		t.Fatalf("peek must not leave use.go:\n%s", s.Text())
	}
}

func paletteRow(t testing.TB, tm *rig.Term, query, title string) string {
	t.Helper()
	tm.Press("f1")
	tm.WaitFor("Command Palette")
	tm.Type(query)
	s := tm.WaitFor(title)
	_, y, _ := s.Find(title)
	row := s.Line(y)
	tm.Press("esc")
	tm.WaitGone("Command Palette")
	return row
}

func TestPaletteShowsF12ForDefinitionInCodeAndForSaveAsInMarkdown(t *testing.T) {
	dir := project(t, map[string]string{"notes.md": "# Notes\n", "go.mod": "module m\n", "main.go": "package main\n\nfunc main() {}\n"})
	tm := open(t, dir, "notes.md", harness.Launch{})
	if row := paletteRow(t, tm, "save as", "Save As"); !strings.Contains(row, "F12") {
		t.Fatalf("in markdown Save As must show F12: %q", row)
	}
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("main.go")
	tm.WaitFor("main.go")
	tm.Press("enter")
	tm.WaitForFunc("main.go is active", func(s *rig.Screen) bool { return strings.Contains(activeTab(s), "main.go") })
	if row := paletteRow(t, tm, "go to definition", "Go to Definition"); !strings.Contains(row, "F12") {
		t.Fatalf("in a code file Go to Definition must show F12: %q", row)
	}
	if row := paletteRow(t, tm, "save as", "Save As"); strings.Contains(row, "F12") {
		t.Fatalf("in a code file F12 belongs to Go to Definition, not Save As: %q", row)
	}
}

func TestGoToDefinitionCanBeRebound(t *testing.T) {
	config := noServers + "\n[keybindings]\n\"code.go-to-definition\" = [\"alt+d\"]\n"
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{Config: config})
	goTo(tm, 10, 17)
	tm.Press("alt+d")
	tm.WaitFor("func Open(path string) (*Store, error)")
	expectStatus(t, tm, "Ln 13, Col 10")
	if row := paletteRow(t, tm, "go to definition", "Go to Definition"); !strings.Contains(row, "Alt+D") || strings.Contains(row, "F12") {
		t.Fatalf("the palette must show the user's key only: %q", row)
	}
	tm.Press("f12")
	tm.WaitFor("Save As")
}
