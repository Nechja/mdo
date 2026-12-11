package git_test

import (
	"slices"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func paletteRows(t testing.TB, tm *rig.Term, word string) []string {
	t.Helper()
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(word)
	scr := tm.WaitStable(200e6)
	x, y, ok := scr.Find("⌕ " + word)
	if !ok {
		t.Fatalf("palette query %q not shown:\n%s", word, scr.Text())
	}
	var rows []string
	for row := y + 2; row < y+12; row++ {
		line := []rune(scr.Line(row))
		if x > len(line) || x < 2 || line[x-2] != '│' {
			break
		}
		inside, _, ok := strings.Cut(string(line[x-1:]), "│")
		if !ok {
			break
		}
		label, _, _ := strings.Cut(strings.TrimSpace(inside), "  ")
		if label == "" {
			break
		}
		rows = append(rows, label)
	}
	tm.Press("esc")
	tm.WaitGone("Type a command")
	return rows
}

type intent struct {
	word string
	top  string
}

var everydayIntents = []intent{
	{"template", "File: New from Template…"},
	{"gallery", "File: New from Template…"},
	{"new from template", "File: New from Template…"},
	{"memo", "File: New File"},
	{"letter", "File: New File"},
	{"invoice", "File: New from Template…"},
	{"spell", "Tools: Check Spelling…"},
	{"spelling", "Tools: Check Spelling…"},
	{"compare", compareCommand},
	{"changes", compareCommand},
	{"budget", "Mathlines: New Spreadsheet…"},
	{"spreadsheet", "Mathlines: New Spreadsheet…"},
	{"table", "Insert: Insert Table…"},
	{"change", "Edit: Change "},
	{"version", "Edit: Compare with Previous Version…"},
	{"history", "Edit: Compare with Previous Version…"},
	{"backup", "Backup: Set Up Backup…"},
	{"export", "File: Export…"},
	{"today", "File: Open Today's Note"},
	{"journal", "File: Open Today's Note"},
	{"rename", "File: Rename File…"},
	{"search", "Links: Search Notes…"},
	{"carry", "File: Carry Over Open Tasks"},
}

func developerIntents() []intent {
	developer := map[string]string{
		"changes": "Git: Open Changes", "history": "Git: File History…", "search": "Search: Project Files…",
		"backup": "Edit: Compare with Previous Version…",
	}
	var out []intent
	for _, in := range everydayIntents {
		if top, ok := developer[in.word]; ok {
			in.top = top
		}
		out = append(out, in)
	}
	return append(out, intent{"log", "Git: Repository History…"})
}

const compareCommand = "Compare with "

func checkIntents(t *testing.T, tm *rig.Term, intents []intent) map[string][]string {
	t.Helper()
	seen := map[string][]string{}
	for _, in := range intents {
		rows := paletteRows(t, tm, in.word)
		seen[in.word] = rows
		if len(rows) == 0 || !strings.HasPrefix(rows[0], in.top) && !(in.top == compareCommand && strings.Contains(rows[0], compareCommand)) {
			t.Errorf("%q: top command %q, want %q (rows %q)", in.word, first(rows), in.top, rows)
		}
	}
	return seen
}

func first(rows []string) string {
	if len(rows) == 0 {
		return ""
	}
	return rows[0]
}

func expectOrder(t *testing.T, word string, rows []string, want ...string) {
	t.Helper()
	if len(rows) < len(want) || !slices.Equal(rows[:len(want)], want) {
		t.Errorf("%q lists %q, want it to start with %q", word, rows, want)
	}
}

func expectAmongFirst(t *testing.T, word string, rows []string, want ...string) {
	t.Helper()
	top := rows[:min(len(rows), len(want)+1)]
	for _, label := range want {
		if !slices.Contains(top, label) {
			t.Errorf("%q lists %q, want %q among the first %d", word, rows, label, len(top))
		}
	}
}

func expectAbsent(t *testing.T, word string, rows []string, label string) {
	t.Helper()
	for _, row := range rows {
		if strings.Contains(row, label) {
			t.Errorf("%q lists %q: %q", word, label, rows)
		}
	}
}

func TestUJPaletteIntentsInAPlainNotesFolder(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("memo.md", "# Memo\n\nHello there.\n")
	tm := s.open("memo.md", harness.Launch{})
	tm.WaitFor("Hello there.")
	seen := checkIntents(t, tm, everydayIntents)
	expectOrder(t, "template", seen["template"], "File: New from Template…", "File: Save as Template…")
	expectAmongFirst(t, "table", seen["table"], "Insert: Insert Table…", "Mathlines: New Spreadsheet…")
	for _, word := range []string{"carry", "tasks", "spreadsheet", "budget"} {
		rows := seen[word]
		if rows == nil {
			rows = paletteRows(t, tm, word)
		}
		expectAbsent(t, word, rows, "Compare with Previous Version")
	}
	if deck := slices.IndexFunc(seen["export"], func(row string) bool { return strings.HasPrefix(row, "Deck:") }); deck >= 0 && deck < slices.Index(seen["export"], "File: Export as HTML") {
		t.Errorf("a note ranks slide exports above its own exports: %q", seen["export"])
	}
	for _, word := range []string{"git", "commit", "branch", "push"} {
		for _, row := range paletteRows(t, tm, word) {
			if strings.HasPrefix(row, "Git: ") && row != "Backup: Set Up Backup…" {
				t.Errorf("%q lists a Git tool outside a repository: %q", word, row)
			}
		}
	}
	expectAbsent(t, "symbol", paletteRows(t, tm, "symbol"), "Symbol in Project")
	expectAbsent(t, "language server", paletteRows(t, tm, "language server"), "Restart Language Server")
	if strings.Contains(statusLine(tm.Screen()), "LF") || strings.Contains(statusLine(tm.Screen()), "Spaces:") {
		t.Errorf("a note shows LF and indentation in the status bar: %q", statusLine(tm.Screen()))
	}
	goMenuHasCodeNavigation(t, tm, false)
	editAndCompare(t, tm, "Edit: Compare with Saved Version", "Edit: Compare with Previous Version…", "Edit: Compare with Another Note…")
}

func goMenuHasCodeNavigation(t *testing.T, tm *rig.Term, want bool) {
	t.Helper()
	harness.ClickMenu(t, tm, "Go")
	menu := tm.WaitFor("Go to Line")
	if menu.Contains("Code Navigation") != want {
		t.Errorf("Go menu shows Code Navigation: %v, want %v:\n%s", !want, want, menu.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Go to Line")
}

func editAndCompare(t *testing.T, tm *rig.Term, want ...string) {
	t.Helper()
	tm.Press("ctrl+end")
	tm.Type(" More.")
	tm.WaitFor("More.")
	expectAmongFirst(t, "compare", paletteRows(t, tm, "compare"), want...)
	expectAmongFirst(t, "changes", paletteRows(t, tm, "changes"), want[:2]...)
}

func TestUJPaletteIntentsInACodeRepository(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{
		"go.mod":    "module example.com/tool\n\ngo 1.22\n",
		"main.go":   "package main\n\nfunc main() {}\n",
		"README.md": "# Tool\n\nHow to use it.\n",
	})
	tm := s.open("README.md", harness.Launch{})
	tm.WaitFor("How to use it.")
	checkIntents(t, tm, developerIntents())
	goMenuHasCodeNavigation(t, tm, true)
	tm.Press("ctrl+end")
	tm.Type(" More.")
	tm.WaitFor("More.")
	expectAmongFirst(t, "compare", paletteRows(t, tm, "compare"), "Edit: Compare with Saved Version", "Edit: Compare with Previous Version…", "Edit: Compare with Another Note…", "Git: Compare with Branch…")
	expectOrder(t, "changes", paletteRows(t, tm, "changes"), "Git: Open Changes", "Edit: Compare with Saved Version")
	if rows := paletteRows(t, tm, "commit"); !slices.Contains(rows, "Git: Commit…") {
		t.Errorf("a code repository keeps the Git commands: %q", rows)
	}
}

var backupCommands = []string{"Backup: Back Up Now", "Backup: Copy Backup to Another Place…", "Backup: Turn Off Backup"}

func TestUJBackedUpFolderShowsOnlyBackup(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.git("init", "-q")
	s.write("memo.md", "# Memo\n\nHello there.\n")
	s.git("add", "-A")
	s.git("-c", "user.name=MDO backup", "-c", "user.email=mdo@localhost", "commit", "-qm", "Start backup")
	s.write("memo.md", "# Memo\n\nHello there, changed.\n")
	config := gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n" + backedUp(s.dir)
	tm := s.open("memo.md", harness.Launch{Config: config})
	tm.WaitFor("Hello there, changed.")
	waitStatus(tm, "Backed up")
	sc := tm.Screen()
	if line := statusLine(sc); strings.Contains(line, "main") {
		t.Errorf("a backed-up notes folder shows the branch: %q", line)
	}
	if strings.Contains(sc.Text(), "memo.md M") || strings.Contains(sc.Text(), "memo.md  M") {
		t.Errorf("a backed-up notes folder shows git badges in the file tree:\n%s", sc.Text())
	}
	if strings.Contains(sc.Line(2), "⎇") {
		t.Errorf("a backed-up notes folder has a Source Control panel: %q", sc.Line(2))
	}
	expectOrder(t, "backup", paletteRows(t, tm, "backup"), "Backup: Back Up Now")
	for _, word := range []string{"commit", "branch", "push", "stage"} {
		for _, row := range paletteRows(t, tm, word) {
			if strings.HasPrefix(row, "Git: ") && !slices.Contains(backupCommands, row) {
				t.Errorf("%q lists a Git tool in a backed-up notes folder: %q", word, row)
			}
		}
	}
	harness.ClickMenu(t, tm, "Backup")
	menu := tm.WaitFor("Back Up Now")
	for _, want := range []string{"Compare with Previous Version…", "Turn Off Backup", "Copy Backup to Another Place…"} {
		if !menu.Contains(want) {
			t.Errorf("the Backup menu lacks %q:\n%s", want, menu.Text())
		}
	}
	for _, gone := range []string{"Switch Branch…", "Stage All Changes", "Commit…"} {
		if menu.Contains(gone) {
			t.Errorf("the Backup menu has %q in a backed-up notes folder:\n%s", gone, menu.Text())
		}
	}
}

func TestUJShowGitToolsBringsBackTheGitClient(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.git("init", "-q")
	s.write("memo.md", "# Memo\n")
	s.git("add", "-A")
	s.git("-c", "user.name=MDO backup", "-c", "user.email=mdo@localhost", "commit", "-qm", "Start backup")
	config := gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\nshow_git_tools = true\n" + backedUp(s.dir)
	tm := s.open("memo.md", harness.Launch{Config: config})
	waitStatus(tm, "main")
	harness.ClickMenu(t, tm, "Git")
	menu := tm.WaitFor("Commit…")
	if !menu.Contains("Branches") || !menu.Contains("Stage All Changes") {
		t.Errorf("Show Git tools keeps the Git menu whole:\n%s", menu.Text())
	}
}
