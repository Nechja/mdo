package deck

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const binaryPackage = "./cmd/mdo"

const talkName = "talk.md"

func talkSource(t testing.TB) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", talkName))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const autosaveOff = "[autosave]\nmode = \"off\"\n"

type launch struct {
	cols, rows int
	theme      string
	env        []string
	config     string
	motion     bool
	keyboard   rig.Keyboard
	files      map[string]string
	open       string
}

func start(t testing.TB, l launch) *rig.Term {
	t.Helper()
	dir := t.TempDir()
	if l.files == nil {
		l.files = map[string]string{talkName: talkSource(t)}
	}
	for name, content := range l.files {
		harness.WriteFile(t, filepath.Join(dir, name), content)
	}
	var args []string
	if l.theme != "" {
		args = append(args, "--theme", l.theme)
	}
	if l.open == "" && len(l.files) == 1 {
		for name := range l.files {
			l.open = name
		}
	}
	args = append(args, ".")
	if l.open != "" && l.open != "-" {
		args = append(args, l.open)
	}
	return harness.Start(t, harness.Launch{
		Cmd: binaryPackage, Args: args, Dir: dir, Cols: l.cols, Rows: l.rows, Env: l.env,
		Config: l.config, Motion: l.motion, Keyboard: l.keyboard,
	})
}

func startTalk(t testing.TB, l launch) *rig.Term {
	t.Helper()
	tm := start(t, l)
	tm.WaitFor("# Plain Text Slides")
	return tm
}

func themeNamed(id string) *theme.Theme { return theme.NewRegistry().GetOrDefault(id) }

func rigColor(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func find(t testing.TB, s *rig.Screen, text string) (x, y int) {
	t.Helper()
	x, y, ok := s.Find(text)
	if !ok {
		t.Fatalf("%q is not on the screen:\n%s", text, s.Text())
	}
	return x, y
}

func clickMenu(t testing.TB, tm *rig.Term, title string) {
	t.Helper()
	line := tm.Screen().Line(0)
	x := strings.Index(line, " "+title+" ")
	if x < 0 {
		t.Fatalf("menu %q is not in the menu bar %q", title, line)
	}
	tm.Click(len([]rune(line[:x]))+2, 0)
}

func runPalette(tm *rig.Term, query, label string) {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(query)
	tm.WaitFor(label)
	tm.Press("enter")
	tm.WaitGone("─ Command Palette ─")
}

func readTalk(t testing.TB, tm *rig.Term) string {
	t.Helper()
	return harness.ReadFile(t, filepath.Join(tm.Dir(), talkName))
}

func save(tm *rig.Term, name string) {
	tm.Press("ctrl+s")
	tm.WaitFor("Saved " + name)
}

func quit(t testing.TB, tm *rig.Term) {
	t.Helper()
	harness.Quit(t, tm)
}

const opsName = "ops.md"

const opsSource = "# One\n\nalpha\n\n---\n\n## Two\n\nbeta\n\n---\n\n## Three\n\ngamma\n"

func startOps(t testing.TB, l launch) *rig.Term {
	t.Helper()
	l.files = map[string]string{opsName: opsSource}
	tm := start(t, l)
	tm.WaitFor("# One")
	tm.WaitFor("Slide 1/3")
	return tm
}

func readOps(t testing.TB, tm *rig.Term) string {
	t.Helper()
	return harness.ReadFile(t, filepath.Join(tm.Dir(), opsName))
}

func lineNumber(t testing.TB, source, line string) int {
	t.Helper()
	for i, l := range strings.Split(source, "\n") {
		if l == line {
			return i + 1
		}
	}
	t.Fatalf("line %q is not in the source", line)
	return 0
}

func goToLine(tm *rig.Term, line int) {
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type(strconv.Itoa(line))
	tm.Press("enter")
	tm.WaitFor(fmt.Sprintf("Ln %d, Col 1", line))
}

func present(tm *rig.Term, total int) *rig.Screen {
	tm.Press("f5")
	return tm.WaitFor(fmt.Sprintf("1 / %d", total))
}

func cellAt(t testing.TB, s *rig.Screen, text string) rig.Cell {
	t.Helper()
	x, y := find(t, s, text)
	return s.Cell(x, y)
}

func screenHas(s *rig.Screen, pred func(rig.Cell) bool) bool {
	cols, rows := s.Size()
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if pred(s.Cell(x, y)) {
				return true
			}
		}
	}
	return false
}

func hasBlockGlyphs(s *rig.Screen) bool {
	return strings.ContainsAny(s.Text(), "▀▄█")
}

func waitFile(t testing.TB, path, want, context string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, err := os.ReadFile(path)
		if err == nil && string(data) == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: file on disk is\n%q\nwant\n%q", context, data, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func quitDiscarding(t testing.TB, tm *rig.Term, names ...string) {
	t.Helper()
	tm.Press("ctrl+q")
	switch len(names) {
	case 0:
	case 1:
		tm.WaitFor("Save changes to " + names[0] + "?")
		tm.Press("right", "enter")
	default:
		s := tm.WaitFor("Save them before quitting?")
		for _, name := range names {
			if !s.Contains("  " + name) {
				t.Fatalf("the quit dialog does not list %s:\n%s", name, s.Text())
			}
		}
		x, y := find(t, s, "Don't Save")
		tm.Click(x, y)
	}
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}
