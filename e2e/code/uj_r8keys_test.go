package code_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJR8TrustToastNamesItsPaletteTwin(t *testing.T) {
	fake := rig.Build(t, fakeLSP)
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{Cols: 80, Rows: 24, Home: t.TempDir(), Config: untrusted(fake)})
	sc := tm.WaitFor("Language servers can run")
	text := strings.Join(strings.Fields(sc.Text()), " ")
	if !strings.Contains(text, "Trust This") || !strings.Contains(sc.Text(), "›") {
		t.Fatalf("the click-only trust toast should name the palette command a keyboard can reach:\n%s", sc.Text())
	}
	tm.Press("f1")
	tm.WaitFor("Command Palette")
	tm.Type("trust this project")
	tm.WaitFor("Trust This Project")
}

func TestUJR8EscClosesTheFocusedSearchPanel(t *testing.T) {
	tm := open(t, project(t, pyProject), "zoo/main.py", harness.Launch{Cols: 80, Rows: 24})
	tm.Press("alt+shift+f")
	tm.WaitFor("Aa")
	tm.Type("animal")
	tm.WaitFor("results in")
	tm.Press("esc")
	tm.WaitGone("Aa")
	tm.WaitGone("results in")
	tm.Type("#")
	tm.WaitFor("#")
	tm.Press("alt+shift+f")
	tm.WaitFor("Aa")
}

func TestUJR8FindInProjectWorksFromWelcomeAndNeverOpensTheFileMenu(t *testing.T) {
	dir := project(t, goProject)
	writeTree(t, dir, map[string]string{"CONTRIBUTING.md": "# Contributing\n\nBe kind.\n"})
	tm := harness.Start(t, harness.Launch{Cmd: binary, Dir: dir, Args: []string{"."}, Cols: 80, Rows: 24, Config: noServers})
	sc := tm.WaitFor("Find in Project")
	if !sc.Contains("Alt+Shift+F") {
		t.Fatalf("welcome advertises project search:\n%s", sc.Text())
	}
	tm.Press("alt+shift+f")
	tm.WaitFor("Aa")
	tm.ExpectNoText("New File")
	tm.Press("esc")
	tm.WaitGone("Aa")
}

func TestUJR8AltShiftLetterInANoteNeverOpensAMenu(t *testing.T) {
	dir := project(t, goProject)
	writeTree(t, dir, map[string]string{"CONTRIBUTING.md": "# Contributing\n\nBe kind.\n"})
	tm2 := open(t, dir, "CONTRIBUTING.md", harness.Launch{Cols: 80, Rows: 24})
	tm2.WaitFor("Be kind.")
	tm2.Press("alt+shift+f")
	tm2.Type("x")
	tm2.WaitFor("x# Contributing")
	tm2.ExpectNoText("Move File")
	if _, err := os.Stat(filepath.Join(dir, "CONTRIBUTING.md")); err != nil {
		t.Fatalf("CONTRIBUTING.md moved: %v", err)
	}
}
