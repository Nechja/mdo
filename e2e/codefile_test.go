package e2e

import (
	"maps"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func newNote(tm *rig.Term) {
	harness.RunPalette(tm, "new note", "File: New Note")
	rowContains(tm, tabRow, "Untitled")
}

func goRepo(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/tool\n\ngo 1.22\n")
	writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
	writeFile(t, filepath.Join(dir, "lib", "parse.go"), "package lib\n")
	writeFile(t, filepath.Join(dir, "lib", "parse_test.go"), "package lib\n")
	writeFile(t, filepath.Join(dir, "scripts", "build.sh"), "#!/bin/sh\necho ok\n")
	writeFile(t, filepath.Join(dir, "README.md"), "# Tool\n")
	return dir
}

func typeScriptRepo(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "package.json"), "{\"name\": \"shop\"}\n")
	for _, name := range []string{"index.ts", "cart.ts", "price.ts"} {
		writeFile(t, filepath.Join(dir, "src", name), "export const x = 1\n")
	}
	writeFile(t, filepath.Join(dir, "src", "legacy.js"), "module.exports = {}\n")
	return dir
}

func notesFolder(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "groceries.md"), "# Groceries\n\n- oats\n")
	writeFile(t, filepath.Join(dir, "journal", "monday.md"), "Rain all day.\n")
	return dir
}

func newSubmenu(t testing.TB, tm *rig.Term) *rig.Screen {
	t.Helper()
	tm.Press("alt+f")
	tm.WaitFor("Open Recent")
	tm.Press("right")
	s := tm.WaitFor("From Template…")
	tm.Press("esc")
	tm.Press("esc")
	tm.WaitGone("From Template…")
	return s
}

func newMenuRow(s *rig.Screen, pattern string) int {
	re := regexp.MustCompile(pattern)
	for y := range s.Lines() {
		if re.MatchString(s.Line(y)) {
			return y
		}
	}
	return -1
}

func openCodeFilePicker(tm *rig.Term) *rig.Screen {
	harness.RunPalette(tm, "new code", "File: New Code File…")
	return tm.WaitFor("New Code File")
}

func pickerOrder(t testing.TB, tm *rig.Term, labels ...string) {
	t.Helper()
	s := tm.WaitStable(250 * time.Millisecond)
	first := pickerFirstRow(t, s)
	for i, label := range labels {
		line := s.Line(first + i)
		if !regexp.MustCompile(`(^|[^\w+#])` + regexp.QuoteMeta(label) + `($|[^\w+#])`).MatchString(line) {
			t.Fatalf("picker row %d should be %s, got %q\n%s", i, label, line, s.Text())
		}
	}
}

func TestCodeFileGoSavesWithGoExtensionAndExactBytes(t *testing.T) {
	t.Parallel()
	dir := notesFolder(t)
	before := folderSnapshot(t, dir)
	tm := start(t, launch{dir: dir, config: autosaveOff})
	tm.WaitFor("groceries.md")
	openCodeFilePicker(tm)
	pickerOrder(t, tm, "Go", "Bash")
	tm.Press("enter")
	rowContains(tm, tabRow, "Untitled")
	tm.Type("package main")
	tm.Press("enter")
	tm.Press("enter")
	tm.Type("var answer = 42")
	tm.WaitFor("var answer = 42")
	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.WaitFor("Untitled-1.go")
	tm.Press("ctrl+a")
	tm.Type("cmd/answer")
	tm.Press("enter")
	path := filepath.Join(dir, "cmd", "answer.go")
	waitFileContains(t, path, "var answer = 42")
	expectFile(t, path, "package main\n\nvar answer = 42\n")
	rowContains(tm, tabRow, "answer.go")
	quit(t, tm)
	after := folderSnapshot(t, dir)
	delete(after, "cmd/")
	delete(after, filepath.Join("cmd", "answer.go"))
	if !maps.Equal(before, after) {
		t.Fatalf("only the new file should appear:\n%v\n%v", before, after)
	}
}

func TestCodeFilePickerPutsTheFolderLanguagesFirst(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		dir   func(testing.TB) string
		wait  string
		order []string
	}{
		{"go repo", goRepo, "go.mod", []string{"Go", "Bash"}},
		{"typescript repo", typeScriptRepo, "package.json", []string{"TypeScript", "JavaScript", "Go", "Bash"}},
		{"notes folder", notesFolder, "groceries.md", []string{"Go", "Bash"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tm := start(t, launch{dir: c.dir(t), config: autosaveOff})
			tm.WaitFor(c.wait)
			openCodeFilePicker(tm)
			pickerOrder(t, tm, c.order...)
			tm.Type("python")
			tm.WaitFor("Python")
			tm.Press("esc")
			quit(t, tm)
		})
	}
}

func TestCtrlNInAGoRepoCreatesANamedFileWithItsFolders(t *testing.T) {
	t.Parallel()
	dir := goRepo(t)
	before := folderSnapshot(t, dir)
	tm := start(t, launch{dir: dir, config: autosaveOff})
	tm.WaitFor("go.mod")
	menu := newSubmenu(t, tm)
	file, note, code := newMenuRow(menu, `│ File…\s+Ctrl\+N`), newMenuRow(menu, `│ Note\s+│`), newMenuRow(menu, `│ Code File…`)
	if file < 0 || note != file+1 || code != note+1 {
		t.Fatalf("File… (Ctrl+N), Note, Code File… should lead the New menu:\n%s", menu.Text())
	}
	tm.Press("ctrl+n")
	tm.WaitFor("New File")
	tm.Type("cmd/x/main.go")
	tm.Press("enter")
	rowContains(tm, tabRow, "main.go")
	expectFile(t, filepath.Join(dir, "cmd", "x", "main.go"), "")

	tm.Press("ctrl+n")
	tm.WaitFor("New File")
	tm.Type("lib/parse.go")
	tm.WaitFor("Already exists")
	tm.Press("enter")
	tm.WaitFor("Already exists")
	tm.Press("esc")
	tm.WaitGone("Already exists")
	expectFile(t, filepath.Join(dir, "lib", "parse.go"), "package lib\n")
	quit(t, tm)

	after := folderSnapshot(t, dir)
	for _, added := range []string{"cmd/", filepath.Join("cmd", "x") + "/", filepath.Join("cmd", "x", "main.go")} {
		if _, ok := after[added]; !ok {
			t.Fatalf("%s missing: %v", added, after)
		}
		delete(after, added)
	}
	if !maps.Equal(before, after) {
		t.Fatalf("existing files changed:\n%v\n%v", before, after)
	}
}

func TestCtrlNInANotesFolderStillMakesANote(t *testing.T) {
	t.Parallel()
	dir := notesFolder(t)
	before := folderSnapshot(t, dir)
	tm := start(t, launch{dir: dir, config: autosaveOff})
	tm.WaitFor("groceries.md")
	menu := newSubmenu(t, tm)
	note, code := newMenuRow(menu, `│ Note\s+Ctrl\+N`), newMenuRow(menu, `│ Code File…`)
	if note < 0 || code != note+1 || newMenuRow(menu, `│ File…`) >= 0 {
		t.Fatalf("Note (Ctrl+N) then Code File… should lead the New menu:\n%s", menu.Text())
	}
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	tm.ExpectNoText("New File")
	tm.Type("# Picnic")
	tm.WaitFor("Picnic")
	tm.Press("ctrl+s")
	tm.WaitFor("Picnic.md")
	tm.Press("esc")
	tm.Press("ctrl+q")
	tm.WaitFor("Unsaved changes")
	tm.ClickText("Don't Save")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if after := folderSnapshot(t, dir); !maps.Equal(before, after) {
		t.Fatalf("folder changed:\n%v\n%v", before, after)
	}
}

const rawNote = "---\ntitle: Sample\n---\n# Heading One\n\nLine with break  \nnext line\n\n[site](https://example.com)\n\n| a | b |\n| - | - |\n| 1 | 2 |\n"

const numbersOff = autosaveOff + "[editor]\nline_numbers = false\n"

var numberedLink = regexp.MustCompile(`\b9\s+$`)

func linkPrefix(s *rig.Screen) (string, bool) {
	x, y, ok := s.Find("[site](https://example.com)")
	if !ok {
		return "", false
	}
	return string([]rune(s.Line(y))[:x]), true
}

func headingCell(s *rig.Screen) (rig.Cell, bool) {
	x, y, ok := s.Find("# Heading One")
	if !ok {
		return rig.Cell{}, false
	}
	return s.Cell(x+2, y), true
}

func documentView(tm *rig.Term) rig.Cell {
	s := tm.WaitForFunc("the document without line numbers", func(s *rig.Screen) bool {
		prefix, ok := linkPrefix(s)
		return ok && !numberedLink.MatchString(prefix)
	})
	cell, _ := headingCell(s)
	return cell
}

func expectCodeView(tm *rig.Term, document rig.Cell) {
	tm.WaitForFunc("raw markdown as code with line numbers", func(s *rig.Screen) bool {
		prefix, ok := linkPrefix(s)
		cell, found := headingCell(s)
		return ok && found && numberedLink.MatchString(prefix) && cell != document && s.Contains("| - | - |") && s.Contains("title: Sample")
	})
}

func expectDocumentView(t testing.TB, tm *rig.Term, document rig.Cell) {
	t.Helper()
	if got := documentView(tm); got != document {
		t.Fatalf("heading styled %+v, want the document style %+v", got, document)
	}
}

func TestOpenAsCodeShowsRawMarkdownAndNeverChangesBytes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	home := t.TempDir()
	note := filepath.Join(dir, "plan.md")
	writeFile(t, note, rawNote)
	writeFile(t, filepath.Join(dir, "other.md"), "Other.\n")
	tm := start(t, launch{home: home, dir: dir, args: []string{"plan.md"}, config: numbersOff})
	tm.WaitFor("Heading One")
	harness.GoToLine(tm, "7")
	document := documentView(tm)
	config := readFile(t, filepath.Join(tm.ConfigDir(), "config.toml"))

	harness.RunPalette(tm, "open as code", "View: Open as Code")
	expectCodeView(tm, document)
	tm.Press("ctrl+s")
	harness.RunPalette(tm, "open as document", "View: Open as Document")
	expectDocumentView(t, tm, document)
	harness.RunPalette(tm, "open as code", "View: Open as Code")
	expectCodeView(tm, document)
	tm.Press("ctrl+s")
	tm.WaitStable(300 * time.Millisecond)
	expectFile(t, note, rawNote)

	harness.GoToLine(tm, "7")
	tm.Press("end")
	tm.Type(" more")
	tm.WaitFor("next line more")
	tm.Press("ctrl+s")
	edited := strings.Replace(rawNote, "next line\n", "next line more\n", 1)
	waitFileContains(t, note, "next line more")
	expectFile(t, note, edited)
	waitSessionHolds(t, tm, home, "code-view", note)
	quit(t, tm)

	again := start(t, launch{home: home, dir: dir, args: []string{"plan.md"}, config: numbersOff})
	expectCodeView(again, document)
	rowContains(again, tabRow, "plan.md")
	s := again.WaitStable(250 * time.Millisecond)
	x := findOnRow(t, s, tabRow, "plan.md")
	again.RightClick(x, tabRow)
	again.WaitFor("Open as Document")
	again.ExpectNoText("Open as Code")
	again.ClickText("Open as Document")
	expectDocumentView(t, again, document)
	harness.ClickMenu(t, again, "View")
	again.WaitFor("Open as Code")
	again.ExpectNoText("Open as Document")
	again.Press("esc")
	waitSessionHolds(t, again, home, `key = "code-view"`)
	quit(t, again)

	third := start(t, launch{home: home, dir: dir, args: []string{"plan.md"}, config: numbersOff})
	third.WaitFor("Heading One")
	harness.GoToLine(third, "7")
	expectDocumentView(t, third, document)
	quit(t, third)

	expectFile(t, note, edited)
	expectFile(t, filepath.Join(dir, "other.md"), "Other.\n")
	if got := readFile(t, filepath.Join(tm.ConfigDir(), "config.toml")); got != config {
		t.Fatalf("config.toml changed:\n%s", got)
	}
	if !regexp.MustCompile(`key = "code-view"\n\s*at = .*\n\s*value = \[\]`).MatchString(sessionText(home)) {
		t.Fatalf("Open as Document should forget the file:\n%s", sessionText(home))
	}
}
