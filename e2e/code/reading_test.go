package code_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func TestGoToSymbolInFilePreviewsAndRestoresOnEscape(t *testing.T) {
	tm := open(t, project(t, goProject), "store/store.go", harness.Launch{})
	goTo(tm, 2, 1)
	tm.Press("alt+m")
	s := tm.WaitFor("Go to Symbol in store.go")
	for _, want := range []string{"Store", "items", "New", "Add", "Open", "method in Store"} {
		if !s.Contains(want) {
			t.Fatalf("symbol picker lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Type("Ope")
	expectStatus(t, tm, "Ln 13, Col ")
	tm.Press("esc")
	tm.WaitGone("Go to Symbol in store.go")
	expectStatus(t, tm, "Ln 2, Col 1")
	tm.Press("alt+m")
	tm.WaitFor("Go to Symbol in store.go")
	tm.Type("Add")
	tm.Press("enter")
	tm.WaitGone("Go to Symbol in store.go")
	expectStatus(t, tm, "Ln 9, Col 20")
	tm.Press("alt+left")
	expectStatus(t, tm, "Ln 2, Col 1")
}

func TestGoToSymbolInProjectFindsDefinitionsInOtherFiles(t *testing.T) {
	tm := open(t, project(t, pyProject), "zoo/main.py", harness.Launch{})
	tm.Press("ctrl+t")
	tm.WaitFor("Go to Symbol in Project")
	tm.Type("speak")
	tm.WaitFor("zoo/animals.py:5")
	tm.Press("enter")
	tm.WaitGone("Go to Symbol in Project")
	tm.WaitForFunc("animals.py active", func(s *rig.Screen) bool { return strings.Contains(activeTab(s), "animals.py") })
	expectStatus(t, tm, "Ln 5, Col 14")
	expectStatus(t, tm, "Animal › speak")
}

func TestBreadcrumbsFollowTheCursor(t *testing.T) {
	tm := open(t, project(t, goProject), "store/store.go", harness.Launch{})
	goTo(tm, 10, 3)
	expectStatus(t, tm, "Store › Add")
	goTo(tm, 14, 3)
	tm.WaitForFunc("crumbs show Open only", func(s *rig.Screen) bool {
		line := statusLine(s)
		return strings.Contains(line, "Open") && !strings.Contains(line, "Add")
	})
}

func TestVendoredFilesOpenInViewMode(t *testing.T) {
	files := map[string]string{
		"go.mod":            "module v\n",
		"vendor/lib/lib.go": "package lib\n\nfunc Lib() {}\n",
		"main.go":           "package main\n",
	}
	dir := project(t, files)
	tm := open(t, dir, "vendor/lib/lib.go", harness.Launch{})
	expectStatus(t, tm, "View mode")
	goTo(tm, 3, 1)
	tm.Type("xyz")
	tm.Press("enter", "backspace")
	tm.Paste("pasted")
	expectStatus(t, tm, "read-only")
	if s := tm.Screen(); s.Contains("xyz") || s.Contains("pasted") || !s.Contains("func Lib() {}") {
		t.Fatalf("view mode let an edit through:\n%s", s.Text())
	}
	if got := harness.ReadFile(t, dir+"/vendor/lib/lib.go"); got != files["vendor/lib/lib.go"] {
		t.Fatalf("file changed on disk: %q", got)
	}
	tm.Press("down")
	expectStatus(t, tm, "Ln 4, Col 1")
	tm.Press("f1")
	tm.WaitFor("Command Palette")
	tm.Type("view mode (read")
	tm.WaitFor("View: View Mode (Read-Only)")
	tm.Press("enter")
	expectStatus(t, tm, "Editing lib.go")
	tm.WaitGone("View mode")
	tm.Type("// ok ")
	tm.WaitFor("// ok")
}

func TestMatchingBracketIsHighlightedAndJumpable(t *testing.T) {
	tm := open(t, project(t, goProject), "store/store.go", harness.Launch{Config: "theme = \"trans-dark\"\n[ui]\n" + noServers})
	goTo(tm, 9, 41)
	s := tm.WaitFor("func (s *Store) Add(name string, n int) {")
	x, y, _ := s.Find("func (s *Store) Add(name string, n int) {")
	_, closeY, _ := s.Find("     s.items[name] += n")
	want := colorOf(theme.NewRegistry().GetOrDefault("trans-dark"), theme.MatchingBracket)
	tm.ExpectCellBg(x+len("func (s *Store) Add(name string, n int) "), y, want, 8)
	tm.ExpectCellBg(x, closeY+1, want, 8)
	tm.Press("alt+]")
	expectStatus(t, tm, "Ln 11, Col 1")
	tm.Press("alt+]")
	expectStatus(t, tm, "Ln 9, Col 41")
}

func colorOf(th *theme.Theme, role theme.Role) rig.Color {
	r, g, b := th.Style(role).BG.RGB8()
	return rig.RGB(r, g, b)
}

func TestHoverShowsTheSignatureOfASameFileDefinitionWithoutAServer(t *testing.T) {
	tm := open(t, project(t, goProject), "store/store.go", harness.Launch{})
	goTo(tm, 14, 10)
	tm.Press("alt+k")
	tm.WaitFor("function New · line 7")
	tm.WaitFor("func New() *Store")
	tm.Press("esc")
	tm.WaitGone("function New · line 7")
}
