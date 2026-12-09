package code_test

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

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
	tm.WaitForFunc("crumbs show Animal › speak", func(s *rig.Screen) bool {
		return strings.Contains(crumbRowOf(s, "zoo/animals.py ›"), "Animal › speak")
	})
}

func crumbRowOf(s *rig.Screen, file string) string {
	for y := 0; y < 40; y++ {
		if line := s.Line(y); strings.Contains(line, file) {
			return line
		}
	}
	return ""
}

func crumbRow(s *rig.Screen) string { return crumbRowOf(s, "store/store.go ›") }

func TestBreadcrumbsFollowTheCursorAndScopeGoToSymbol(t *testing.T) {
	tm := open(t, project(t, goProject), "store/store.go", harness.Launch{})
	goTo(tm, 10, 3)
	tm.WaitForFunc("crumbs show Store › Add", func(s *rig.Screen) bool {
		return strings.Contains(crumbRow(s), "store/store.go › Store › Add")
	})
	if strings.Contains(statusLine(tm.Screen()), "Store › Add") {
		t.Fatal("breadcrumbs belong in the editor's crumb row, not the status bar")
	}
	goTo(tm, 14, 3)
	tm.WaitForFunc("crumbs show Open only", func(s *rig.Screen) bool {
		row := crumbRow(s)
		return strings.Contains(row, "› Open") && !strings.Contains(row, "Add")
	})
	goTo(tm, 10, 3)
	s := tm.WaitForFunc("crumbs show Store › Add", func(s *rig.Screen) bool {
		return strings.Contains(crumbRow(s), "› Store ›")
	})
	_, y, _ := s.Find("store/store.go ›")
	x := strings.Index(s.Line(y), "› Store")
	tm.Click(len([]rune(s.Line(y)[:x]))+3, y)
	s = tm.WaitFor("Go to Symbol in Store")
	tm.Type("Open")
	tm.WaitForFunc("Open is outside the Store scope", func(s *rig.Screen) bool {
		return s.Contains("Go to Symbol in Store") && !s.Contains("function")
	})
	tm.Press("ctrl+a", "backspace")
	tm.Type("Add")
	tm.WaitFor("method in Store")
	tm.Press("enter")
	expectStatus(t, tm, "Ln 9, Col 20")
}

func longGo() string {
	var b strings.Builder
	b.WriteString("package big\n\nfunc Long() {\n\tif true {\n")
	for i := 0; i < 40; i++ {
		b.WriteString("\t\tx" + itoa(i) + " := " + itoa(i) + "\n")
	}
	b.WriteString("\t\twide := \"" + strings.Repeat("w", 220) + "WIDEEND\"\n")
	b.WriteString("\t}\n}\n\nfunc Short() {}\n")
	return b.String()
}

func TestCodeFilesFoldShowGuidesStickyScopesAndDoNotWrap(t *testing.T) {
	dir := project(t, map[string]string{"go.mod": "module big\n", "big.go": longGo(), "notes.md": "# Notes\n\n" + strings.Repeat("wrapped words ", 30) + "TAIL\n"})
	tm := open(t, dir, "big.go", harness.Launch{Keyboard: rig.KeyboardLegacy})
	s := tm.WaitFor("x0 := 0")
	if s.Contains("WIDEEND") {
		t.Fatalf("a code file wrapped its long line:\n%s", s.Text())
	}
	_, y, _ := s.Find("x0 := 0")
	x, _, _ := s.Find("if true {")
	if got := s.Region(x-4, y, 5, 1).Line(0); got != "│   │" {
		t.Fatalf("indent guides on a body row = %q\n%s", got, s.Text())
	}
	goTo(tm, 30, 1)
	s = tm.WaitForFunc("the function and if scopes stick to the top", func(s *rig.Screen) bool {
		_, fy, fok := s.Find("func Long() {")
		_, iy, iok := s.Find("if true {")
		return fok && iok && iy == fy+1 && !s.Contains("package big")
	})
	goTo(tm, 3, 1)
	tm.Press("alt+{")
	s = tm.WaitFor("44 lines")
	if s.Contains("x0 := 0") || !s.Contains("func Short() {}") {
		t.Fatalf("func Long did not fold:\n%s", s.Text())
	}
	tm.Press("alt+}")
	tm.WaitFor("x0 := 0")
	tm.ExpectNoText("44 lines")
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("notes.md")
	tm.WaitFor("notes.md")
	tm.Press("enter")
	s = tm.WaitFor("TAIL")
	if strings.Contains(s.Text(), "│   │") {
		t.Fatalf("code display options leaked into prose:\n%s", s.Text())
	}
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
	s := tm.WaitForFunc("the crumb row is shown above the code", func(s *rig.Screen) bool {
		return strings.Contains(crumbRow(s), "› Store › Add") && s.Contains("func (s *Store) Add(name string, n int) {")
	})
	x, y, _ := s.Find("func (s *Store) Add(name string, n int) {")
	_, closeY, _ := s.Find("s.items[name] += n")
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

func mdoProcess(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Skip("needs /proc to read the process's CPU time")
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		comm, _ := os.ReadFile("/proc/" + e.Name() + "/comm")
		cwd, _ := os.Readlink("/proc/" + e.Name() + "/cwd")
		if strings.HasPrefix(strings.TrimSpace(string(comm)), "mdo") && cwd == dir {
			return pid
		}
	}
	t.Fatal("cannot find the mdo process")
	return 0
}

func cpuTicks(t *testing.T, pid int) int {
	t.Helper()
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(data[strings.LastIndexByte(string(data), ')')+1:]))
	user, _ := strconv.Atoi(fields[11])
	sys, _ := strconv.Atoi(fields[12])
	return user + sys
}

func bigGoSource(funcs int) string {
	var b strings.Builder
	b.WriteString("package big\n\n")
	for i := range funcs {
		b.WriteString("func F" + itoa(i) + "(name string) string {\n\tif name == \"\" {\n\t\treturn \"none\"\n\t}\n\treturn name\n}\n\n")
	}
	return b.String()
}

func TestALargeFileRefreshesFoldsAndCrumbsAfterAnEditAndThenGoesIdle(t *testing.T) {
	dir := project(t, map[string]string{"go.mod": "module big\n", "big.go": bigGoSource(1500)})
	tm := open(t, dir, "big.go", harness.Launch{Keyboard: rig.KeyboardLegacy})
	tm.WaitFor("func F0(name string) string {")
	tm.Press("ctrl+end")
	tm.Type("func Added() {\n\tif true {\n\t\tx := 1\n\t\t_ = x\n\t}\n}\n")
	tm.Press("up", "up", "up")
	tm.WaitForFunc("the crumbs name the function typed after the edit", func(s *rig.Screen) bool {
		return strings.Contains(crumbRowOf(s, "big.go ›"), "› Added")
	}, 5*time.Second)
	tm.Press("alt+{")
	folded := func(s *rig.Screen) bool { return s.Contains("… ") && s.Contains(" lines") }
	tm.WaitForFunc("a fold over the typed block", folded, 5*time.Second)
	tm.Press("alt+}")
	tm.WaitForFunc("the block unfolded", func(s *rig.Screen) bool { return !folded(s) })
	pid := mdoProcess(t, dir)
	var windows []int
	for range 10 {
		before := cpuTicks(t, pid)
		tm.WaitStable(time.Second)
		used := cpuTicks(t, pid) - before
		windows = append(windows, used)
		if used <= 1 {
			return
		}
	}
	t.Fatalf("mdo never went idle after the edit; CPU ticks per idle second: %v", windows)
}
