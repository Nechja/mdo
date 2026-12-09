package code_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func panel(s *rig.Screen) *rig.Screen {
	cols, rows := s.Size()
	for y := 0; y < rows; y++ {
		if strings.Contains(s.Line(y), "Search ─") {
			return s.Region(0, y, cols, rows-y-1)
		}
	}
	return s
}

func openSearch(tm *rig.Term) {
	tm.Press("alt+shift+f")
	tm.WaitFor("Aa")
}

func TestProjectSearchRespectsIgnoresAndOpensTheHit(t *testing.T) {
	tm := open(t, project(t, goProject), "store/store.go", harness.Launch{})
	goTo(tm, 3, 1)
	openSearch(tm)
	tm.Type("items")
	s := panel(tm.WaitFor("4 results in 2 files"))
	for _, hidden := range []string{"items_gen.go", "debug.log", "logo.bin", "items.js"} {
		if s.Contains(hidden) {
			t.Fatalf("%s is ignored or binary and must not be searched:\n%s", hidden, s.Text())
		}
	}
	if !s.Contains(`return len("items")`) || !s.Contains("items map[string]int") {
		t.Fatalf("hits are missing:\n%s", s.Text())
	}
	tm.Press("enter")
	expectStatus(t, tm, "5 selected")
	expectStatus(t, tm, "Ln 16, Col ")
	if !strings.Contains(activeTab(tm.Screen()), "main.go") {
		t.Fatalf("the first hit is in main.go:\n%s", tm.Screen().Text())
	}
	tm.Press("f4")
	expectStatus(t, tm, "Result 2 of 4")
	expectStatus(t, tm, "Ln 4, Col ")
	tm.Press("alt+left")
	expectStatus(t, tm, "Ln 16, Col ")
}

func TestProjectSearchTogglesCaseWordAndRegex(t *testing.T) {
	tm := open(t, project(t, goProject), "store/store.go", harness.Launch{})
	goTo(tm, 2, 1)
	openSearch(tm)
	tm.Type("STORE")
	tm.WaitFor("results in")
	tm.Press("alt+c")
	tm.WaitFor("No results")
	tm.Press("alt+c")
	tm.WaitFor("results in")
	tm.Press("ctrl+a", "backspace")
	tm.Type("func Ope.")
	tm.WaitFor("No results")
	tm.Press("alt+r")
	tm.WaitFor("2 results in 2 files")
	tm.Type("(")
	tm.WaitFor("Invalid regular expression")
	tm.Press("ctrl+a", "backspace", "alt+r", "alt+w")
	tm.Type("n")
	tm.WaitFor("2 results in 1 file")
	tm.Press("esc")
	tm.WaitForFunc("focus back in the editor", func(s *rig.Screen) bool { return s.Cursor.Y < 20 })
}

func TestProjectSearchSeedsFromTheWordUnderTheCursor(t *testing.T) {
	tm := open(t, project(t, pyProject), "zoo/main.py", harness.Launch{Keyboard: rig.KeyboardKitty})
	goTo(tm, 5, 13)
	tm.Press("ctrl+shift+f")
	if panel(tm.WaitFor("3 results in 2 files")).Contains("site.py") {
		t.Fatal(".venv must be skipped")
	}
}

func TestClickingASearchHitOpensIt(t *testing.T) {
	tm := open(t, project(t, jsProject), "src/main.js", harness.Launch{})
	goTo(tm, 2, 1)
	openSearch(tm)
	tm.Type("trim")
	s := tm.WaitFor("1 result in 1 file")
	x, y := 0, 0
	for _, p := range s.FindAll("text.trim()") {
		if p.Y > 20 {
			x, y = p.X, p.Y
		}
	}
	if y == 0 {
		t.Fatalf("hit row not found:\n%s", s.Text())
	}
	tm.Click(x+6, y)
	tm.WaitForFunc("label.js opened", func(s *rig.Screen) bool { return strings.Contains(activeTab(s), "label.js") })
	expectStatus(t, tm, "Ln 2, Col 19")
}

func TestProjectSearchStreamsThroughAThreeThousandFileProject(t *testing.T) {
	files := map[string]string{"go.mod": "module big\n"}
	for i := range 3000 {
		files[fmt.Sprintf("pkg%02d/f%04d.go", i%40, i)] = fmt.Sprintf("package pkg\n\nfunc F%04d() int { return needle%d }\n", i, i%7)
	}
	files["pkg00/a.go"] = "package pkg\n"
	tm := open(t, project(t, files), "pkg00/a.go", harness.Launch{})
	openSearch(tm)
	tm.Type("needle3")
	tm.WaitFor("429 results in 429 files", 20e9)
	tm.Press("down", "down")
	tm.Press("enter")
	expectStatus(t, tm, "Ln 3, Col ")
}

func TestQuickOpenInACodeFileRespectsGitignoreAndShowsDotfiles(t *testing.T) {
	files := map[string]string{}
	for k, v := range goProject {
		files[k] = v
	}
	files[".github/workflows/ci.yml"] = "on: push\n"
	tm := open(t, project(t, files), "store/store.go", harness.Launch{})
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("ci")
	tm.WaitFor(".github/workflows/ci.yml")
	tm.Press("ctrl+a", "backspace")
	tm.Type("items")
	tm.WaitFor("No matching files")
	tm.Press("ctrl+a", "backspace")
	tm.Type("open.go")
	tm.WaitFor("web/open.go")
	tm.Press("enter")
	tm.WaitForFunc("open.go is active", func(s *rig.Screen) bool { return strings.Contains(activeTab(s), "open.go") })
	tm.Press("alt+left")
	tm.WaitForFunc("store.go is active again", func(s *rig.Screen) bool {
		return strings.Contains(statusLine(s), "store/store.go")
	})
}

func TestStepThroughResultsKeepsWorkingFromANonCodeFile(t *testing.T) {
	files := map[string]string{
		"go.mod": "module z\n",
		"a.go":   "package z\n\nvar zebra = 1\n",
		"b.md":   "# Notes\n\nA zebra here.\n",
		"c.go":   "package z\n\nvar zebraToo = zebra\n",
	}
	tm := open(t, project(t, files), "a.go", harness.Launch{})
	openSearch(tm)
	tm.Type("zebra")
	tm.WaitFor("3 results in 3 files")
	tm.Press("enter")
	tm.WaitForFunc("a.go is active", func(s *rig.Screen) bool { return strings.Contains(activeTab(s), "a.go") })
	tm.Press("f4")
	expectStatus(t, tm, "Result 2 of 3")
	tm.WaitForFunc("b.md is active", func(s *rig.Screen) bool { return strings.Contains(activeTab(s), "b.md") })
	tm.Press("f4")
	expectStatus(t, tm, "Result 3 of 3")
	tm.WaitForFunc("c.go is active", func(s *rig.Screen) bool { return strings.Contains(activeTab(s), "c.go") })
	tm.Press("shift+f4")
	expectStatus(t, tm, "Result 2 of 3")
	tm.WaitForFunc("back on b.md", func(s *rig.Screen) bool { return strings.Contains(activeTab(s), "b.md") })
	tm.Press("shift+f4")
	expectStatus(t, tm, "Result 1 of 3")
	tm.WaitForFunc("back on a.go", func(s *rig.Screen) bool { return strings.Contains(activeTab(s), "a.go") })
}

func TestQuickOpenInASubfolderOfARepoHonoursTheRepoIgnores(t *testing.T) {
	dir := project(t, map[string]string{
		".git/HEAD":               "ref: refs/heads/main\n",
		".git/info/exclude":       "*.secret\n",
		".gitignore":              "*.gen\n/app/build/**\n!/app/build/zz_kept.go\n",
		"app/go.mod":              "module app\n",
		"app/main.go":             "package main\n\nfunc main() {}\n",
		"app/zz_one.gen":          "x\n",
		"app/zz_two.secret":       "x\n",
		"app/zz_three.go":         "package main\n",
		"app/build/zz_kept.go":    "package build\n",
		"app/build/zz_dropped.go": "package build\n",
	})
	tm := open(t, filepath.Join(dir, "app"), "main.go", harness.Launch{})
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("zz_")
	s := tm.WaitFor("build/zz_kept.go")
	s = tm.WaitFor("zz_three.go")
	for _, hidden := range []string{"zz_one.gen", "zz_two.secret", "zz_dropped.go"} {
		if s.Contains(hidden) {
			t.Fatalf("%s is ignored by the repo above the project:\n%s", hidden, s.Text())
		}
	}
}
