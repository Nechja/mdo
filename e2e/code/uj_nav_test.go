package code_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func fillerGo(lines int) string {
	var b strings.Builder
	b.WriteString("package ledger\n\n")
	for i := 3; i < lines; i++ {
		b.WriteString("// filler\n")
	}
	b.WriteString("func Total() int { return 0 }\n")
	return b.String()
}

func TestUJAltLeftOncePathLinkFarDown(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"notes.md":  "# Notes\n\nSee ledger.go:40 for totals.\n",
		"ledger.go": fillerGo(40),
	})
	tm := harness.Start(t, harness.Launch{Cmd: binary, Dir: dir, Args: []string{".", "notes.md"}, Config: noServers})
	sc := tm.WaitFor("See ledger.go")
	x, y, _ := sc.Find("ledger.go:40")
	tm.Click(x+2, y)
	tm.WaitCursor(x+2, y)
	tm.Press("ctrl+]")
	tm.WaitFor("func Total() int")
	tm.WaitForFunc("ledger.go at line 40", func(sc *rig.Screen) bool { return strings.Contains(harness.StatusLine(sc), "Ln 40,") })
	tm.Press("alt+left")
	tm.WaitForFunc("back in the note", func(sc *rig.Screen) bool {
		return sc.Contains("See ledger.go") && strings.Contains(harness.StatusLine(sc), "Ln 3,")
	})
}

func TestUJAltLeftFromTheReferencesPanel(t *testing.T) {
	t.Parallel()
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{})
	goTo(tm, 10, 17)
	tm.Press("f12")
	tm.WaitForFunc("store.go at Open", func(sc *rig.Screen) bool { return strings.Contains(harness.StatusLine(sc), "Ln 13,") })
	tm.Press("shift+f12")
	tm.WaitFor("References to Open")
	tm.Press("alt+left")
	tm.WaitForFunc("back in main.go", func(sc *rig.Screen) bool {
		return strings.Contains(sc.Line(1), "main.go") && strings.Contains(harness.StatusLine(sc), "Ln 10,")
	})
}

func TestUJF12PutsTheCaretAtTheStartOfTheName(t *testing.T) {
	t.Parallel()
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{})
	goTo(tm, 10, 17)
	tm.Press("f12")
	tm.WaitForFunc("caret on the O of Open", func(sc *rig.Screen) bool { return strings.Contains(harness.StatusLine(sc), "Ln 13, Col 6") })
	tm.Press("shift+f12")
	tm.WaitFor("References to Open")
}

func TestUJReferencesPanelClosesWhenSwitchingToAnUnrelatedFile(t *testing.T) {
	t.Parallel()
	dir := project(t, goProject)
	tm := harness.Start(t, harness.Launch{Cmd: binary, Dir: dir, Args: []string{".", "web/open.go", "cmd/shop/main.go"}, Config: noServers})
	tm.WaitFor("func main()")
	goTo(tm, 15, 7)
	tm.Press("shift+f12")
	tm.WaitFor("References to total")
	tm.Press("esc")
	x, y, _ := tm.Screen().Find("open.go")
	tm.Click(x+1, y)
	tm.WaitFor("func Open() string")
	tm.WaitGone("References to total")
}

func TestUJTrustQuestionIsAskedOncePerProject(t *testing.T) {
	fake := rig.Build(t, fakeLSP)
	home := t.TempDir()
	dir := project(t, goProject)
	config := untrusted(fake)
	tm := open(t, dir, "cmd/shop/main.go", harness.Launch{Home: home, Config: config})
	tm.WaitFor("Language servers can run code")
	harness.Quit(t, tm)

	tm = open(t, dir, "cmd/shop/main.go", harness.Launch{Home: home, Config: config})
	expectStatus(t, tm, "fakelsp untrusted")
	tm.ExpectNoText("Language servers can run code")
	tm.Press("f1")
	tm.WaitFor("Command Palette")
	tm.Type("trust this project")
	tm.WaitFor("Code: Trust This Project")
}

func TestUJSaveAsInADocsFolderFollowsItsNaming(t *testing.T) {
	t.Parallel()
	files := map[string]string{"docs/adr/0000-record-architecture-decisions.md": "# ADR 0000 Record architecture decisions\n"}
	for k, v := range goProject {
		files[k] = v
	}
	tm := open(t, project(t, files), "docs/adr/0000-record-architecture-decisions.md", harness.Launch{})
	tm.WaitFor("Record architecture decisions")
	harness.RunPalette(tm, "new note", "File: New Note")
	tm.WaitForFunc("an untitled tab", func(sc *rig.Screen) bool { return strings.Contains(sc.Line(1), "Untitled") })
	tm.Type("# ADR 0001 Bulk discount")
	harness.RunPalette(tm, "save as", "File: Save As…")
	tm.WaitFor("File name")
	tm.WaitFor("docs/adr/0001-bulk-discount.md")
}

func TestUJF12LeavesNothingSelectedSoTypingInserts(t *testing.T) {
	t.Parallel()
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{})
	goTo(tm, 10, 17)
	tm.Press("f12")
	tm.WaitForFunc("caret on the O of Open", func(sc *rig.Screen) bool { return strings.Contains(harness.StatusLine(sc), "Ln 13, Col 6") })
	tm.Type("x")
	tm.WaitFor("func xOpen(path string)")
}

func TestUJSaveAsFromACodeTabSuggestsTheDecisionsFolder(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"docs/adr/0000-record-architecture-decisions.md": "# ADR 0000 Record architecture decisions\n",
		"docs/adr/0001-bulk-discount.md":                 "# ADR 0001 Bulk discount\n",
	}
	for k, v := range goProject {
		files[k] = v
	}
	for title, want := range map[string]string{"# Use Postgres for orders": "docs/adr/0002-use-postgres-for-orders.md", "# ADR-7: Use Postgres for orders": "docs/adr/0002-use-postgres-for-orders.md", "# 3. Use Postgres for orders": "docs/adr/0002-use-postgres-for-orders.md"} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			tm := open(t, project(t, files), "cmd/shop/main.go", harness.Launch{})
			tm.WaitFor("func main()")
			harness.RunPalette(tm, "new note", "File: New Note")
			tm.WaitForFunc("an untitled tab", func(sc *rig.Screen) bool { return strings.Contains(sc.Line(1), "Untitled") })
			tm.Type(title)
			harness.RunPalette(tm, "save as", "File: Save As…")
			tm.WaitFor("File name")
			tm.WaitFor(want)
		})
	}
}

func expectNothingSelected(t *testing.T, tm *rig.Term) {
	t.Helper()
	if status := harness.StatusLine(tm.Screen()); strings.Contains(status, "selected") {
		t.Fatalf("the jump left a selection: %q", status)
	}
}
