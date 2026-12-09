package office_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const binary = "./cmd/mdo"

const budget = `# Budget

Notes about teh plan, see [[Roadmap]].

| Month | Income | Costs | Net         |
|-------|-------:|------:|-------------|
| Jan   |   1200 |   800 | =B2-C2      |
| Feb   |   1350 |   790 | =B3-C3      |
| Total |        |       | =SUM(D2:D3) |
`

const roadmap = `# Roadmap

Ship the office. Back to [[Budget]].

## Later

Nothing yet.
`

const talk = `# Launch

Opening words.

---

# Numbers

- one
- two
`

type office struct {
	files  map[string]string
	open   string
	cols   int
	rows   int
	config string
	env    []string
	motion bool
	kitty  bool
}

func vault() map[string]string {
	return map[string]string{"Budget.md": budget, "Roadmap.md": roadmap, "Talk.md": talk}
}

func start(t testing.TB, o office) *rig.Term {
	t.Helper()
	dir := t.TempDir()
	if o.files == nil {
		o.files = vault()
	}
	harness.WriteTree(t, dir, o.files)
	args := []string{"."}
	if o.open != "" {
		args = append(args, o.open)
	}
	l := harness.Launch{Cmd: binary, Dir: dir, Args: args, Cols: o.cols, Rows: o.rows, Env: o.env, Config: o.config, Motion: o.motion}
	if o.kitty {
		l.Keyboard = rig.KeyboardKitty
	}
	return harness.Start(t, l)
}

const noSidebar = "[sidebar]\nvisible = false\n"

func openBudget(t testing.TB, o office) *rig.Term {
	t.Helper()
	o.open = "Budget.md"
	if o.config == "" {
		o.config = noSidebar
	}
	tm := start(t, o)
	tm.WaitFor("# Budget")
	return tm
}

var goToLine = harness.GoToLine

func openGrid(t testing.TB, o office) *rig.Term {
	t.Helper()
	tm := openBudget(t, o)
	goToLine(tm, "7")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	return tm
}

var find = harness.Find

func rowWith(t testing.TB, s *rig.Screen, text string) string {
	t.Helper()
	_, y := find(t, s, text)
	return s.Line(y)
}

func openMenu(t testing.TB, tm *rig.Term, title, marker string) *rig.Screen {
	t.Helper()
	x, y := find(t, tm.Screen(), " "+title+" ")
	tm.Click(x+1, y)
	return tm.WaitFor(marker)
}

func bodyLine(s *rig.Screen, n int) string { return strings.TrimSpace(s.Line(n + 1)) }
