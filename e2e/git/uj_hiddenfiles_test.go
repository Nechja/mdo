package git_test

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func treeHas(sc *rig.Screen, name string) bool {
	for _, p := range sc.FindAll(name) {
		line := []rune(sc.Line(p.Y))
		end := p.X + len([]rune(name))
		if p.X > 0 && line[p.X-1] == ' ' && (end >= len(line) || line[end] == ' ') {
			return true
		}
	}
	return false
}

func TestUJCodeProjectsShowDotFoldersNotesFoldersHideThem(t *testing.T) {
	t.Parallel()
	code := newRepo(t, map[string]string{
		"go.mod":                   "module example.com/tool\n",
		"main.go":                  "package main\n",
		".github/workflows/ci.yml": "on: push\n",
		".venv/lib/site.py":        "x = 1\n",
		".gitignore":               ".venv/\n",
		"README.md":                "# Tool\n",
	})
	tm := code.open("README.md", harness.Launch{Cols: 120})
	sc := tm.WaitForFunc(".github in the file tree", func(sc *rig.Screen) bool { return treeHas(sc, ".github") })
	if treeHas(sc, ".git") || treeHas(sc, ".venv") {
		t.Fatalf("a code project lists .git or an ignored dot folder:\n%s", sc.Text())
	}
	harness.Quit(t, tm)

	notes := newSandbox(t)
	notes.write("Journal.md", "# Journal\n\nToday.\n")
	notes.write(".drafts/Idea.md", "# Idea\n")
	tm = notes.open("Journal.md", harness.Launch{Cols: 120})
	tm.WaitFor("Today.")
	tm.WaitStable(300e6)
	if treeHas(tm.Screen(), ".drafts") {
		t.Fatalf("a notes folder lists a dot folder:\n%s", tm.Screen().Text())
	}
	runPalette(tm, "Files: Show Hidden Files")
	tm.WaitForFunc(".drafts after Show Hidden Files", func(sc *rig.Screen) bool { return treeHas(sc, ".drafts") })
	runPalette(tm, "Files: Show Hidden Files")
	tm.WaitForFunc(".drafts gone again", func(sc *rig.Screen) bool { return !treeHas(sc, ".drafts") })
	harness.Quit(t, tm)
}
