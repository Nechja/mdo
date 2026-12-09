package code_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJGoMenuPutsCodeNavigationOnTopInACodeFile(t *testing.T) {
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{})
	harness.ClickMenu(t, tm, "Go")
	sc := tm.WaitFor("Go to Definition")
	for _, want := range []string{"Find All References", "Go to Symbol in File", "Search Project Files…", "Alt+Shift+F"} {
		if !sc.Contains(want) {
			t.Fatalf("Go menu lacks %q:\n%s", want, sc.Text())
		}
	}
	if sc.Contains("Code Navigation") {
		t.Fatalf("code items are still buried in a submenu:\n%s", sc.Text())
	}
	_, def, _ := sc.Find("Go to Definition")
	_, line, _ := sc.Find("Go to Line")
	if def > line {
		t.Fatalf("Go to Definition should come first:\n%s", sc.Text())
	}
}

func TestUJPaletteSaysSearchProjectFilesOnce(t *testing.T) {
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{})
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("project files")
	sc := tm.WaitFor("Search: Project Files…")
	if sc.Contains("Search: Search") {
		t.Fatalf("palette doubles the category:\n%s", sc.Text())
	}
}

func TestUJShiftF12OnAKeywordSaysSo(t *testing.T) {
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{})
	goTo(tm, 1, 3)
	tm.Press("shift+f12")
	expectStatus(t, tm, "No references for a keyword")
	tm.ExpectNoText("References to package")
}

func TestUJTrustToastStaysOffTheResultsPanel(t *testing.T) {
	fake := rig.Build(t, fakeLSP)
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{Home: t.TempDir(), Config: untrusted(fake)})
	tm.WaitFor("Language servers can run code")
	goTo(tm, 15, 7)
	tm.Press("shift+f12")
	sc := tm.WaitFor("References to total")
	_, panel, _ := sc.Find("References to total")
	_, toast, ok := sc.Find("Language servers can run code")
	if !ok || toast >= panel {
		t.Fatalf("trust toast covers the results panel:\n%s", sc.Text())
	}
}

func TestUJSaveAsInACodeProjectSaysProject(t *testing.T) {
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{})
	harness.RunPalette(tm, "save as", "File: Save As…")
	sc := tm.WaitFor("File name")
	if !strings.Contains(sc.Text(), "relative to the project") {
		t.Fatalf("Save As prompt:\n%s", sc.Text())
	}
}
