package mathlines_test

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const binary = "./cmd/mdo"

const budget = `# Budget

Back to [[Roadmap]].

| Month | Income | Costs | Net        |
|-------|-------:|------:|------------|
| Jan   |   1200 |   800 | =B2-C2     |
| Feb   |   1350 |   790 | =B3-C3     |
| Total |        |       | =SUM(D2:D3)|
`

const (
	darkTheme  = "progress-dark"
	lightTheme = "trans-light"
)

const autosaveOff = "[autosave]\nmode = \"off\"\n"

type setup struct {
	files  map[string]string
	args   []string
	cols   int
	rows   int
	theme  string
	env    []string
	config string
	kitty  bool
}

func start(t testing.TB, s setup) *rig.Term {
	t.Helper()
	dir := t.TempDir()
	harness.WriteTree(t, dir, s.files)
	config := s.config
	if s.theme != "" {
		config = "theme = \"" + s.theme + "\"\n[ui]\n" + config
	}
	l := harness.Launch{Cmd: binary, Dir: dir, Args: s.args, Cols: s.cols, Rows: s.rows, Env: s.env, Config: config}
	if s.kitty {
		l.Keyboard = rig.KeyboardKitty
	}
	return harness.Start(t, l)
}

func openBudget(t testing.TB, s setup) *rig.Term {
	t.Helper()
	if s.files == nil {
		s.files = map[string]string{"Budget.md": budget}
	}
	if s.args == nil {
		s.args = []string{"Budget.md"}
	}
	tm := start(t, s)
	tm.WaitFor("# Budget")
	return tm
}

var gotoLine = harness.GoToLine

func openGrid(t testing.TB, s setup) *rig.Term {
	t.Helper()
	tm := openBudget(t, s)
	gotoLine(tm, "7")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	return tm
}

var color = harness.Color

var themeOf = harness.Theme

var find = harness.Find

var clickMenu = harness.ClickMenu

func palette(tm *rig.Term, command string) {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(command)
	tm.WaitFor("Mathlines: ")
	tm.Press("enter")
	tm.WaitGone("─ Command Palette ─")
}

func save(t testing.TB, tm *rig.Term, name string) string {
	t.Helper()
	tm.WaitFor(name + " ●")
	tm.Press("ctrl+s")
	tm.WaitGone(name + " ●")
	return harness.ReadFile(t, filepath.Join(tm.Dir(), name))
}

func quitDiscarding(t testing.TB, tm *rig.Term) {
	t.Helper()
	tm.Press("ctrl+q")
	tm.WaitFor("Unsaved changes")
	tm.ClickText("Don't Save")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}
