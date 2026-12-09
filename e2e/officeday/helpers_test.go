package officeday_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const mdo = "./cmd/mdo"

type day struct {
	files  map[string]string
	open   string
	cols   int
	rows   int
	config string
	env    []string
	kitty  bool
}

func start(t testing.TB, d day) *rig.Term {
	t.Helper()
	dir := t.TempDir()
	for name, content := range d.files {
		harness.WriteFile(t, filepath.Join(dir, name), content)
	}
	args := []string{"."}
	if d.open != "" {
		args = append(args, d.open)
	}
	config := d.config
	if config == "" {
		config = "[sidebar]\nvisible = false\n"
	}
	l := harness.Launch{Cmd: mdo, Dir: dir, Args: args, Cols: d.cols, Rows: d.rows, Env: d.env, Config: config}
	if d.kitty {
		l.Keyboard = rig.KeyboardKitty
	}
	return harness.Start(t, l)
}

func palette(tm *rig.Term, query, row string) {
	tm.Press("ctrl+k")
	tm.WaitFor("Type a command")
	tm.Type(query)
	tm.WaitFor(row)
	tm.Press("enter")
	tm.WaitGone("Type a command")
}

func find(t testing.TB, s *rig.Screen, text string) (x, y int) {
	t.Helper()
	x, y, ok := s.Find(text)
	if !ok {
		t.Fatalf("%q is not on the screen:\n%s", text, s.Text())
	}
	return x, y
}

func goToCell(tm *rig.Term, ref string) {
	tm.Press("ctrl+g")
	tm.Type(ref)
	tm.Press("enter")
	tm.WaitFor("Cell " + strings.ToUpper(ref))
}
