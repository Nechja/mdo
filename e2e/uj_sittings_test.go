package e2e

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/history"
)

func savedRows(s *rig.Screen) int {
	n := 0
	for _, line := range s.Lines() {
		if strings.Contains(line, "· saved") || strings.Contains(line, " saves (Tab)") {
			n++
		}
	}
	return n
}

func keepSave(t *testing.T, home, file, text string, at time.Time) {
	t.Helper()
	v := history.NewVersion(at, history.Saved, []byte(text))
	writeFile(t, filepath.Join(home, ".config", "mdo", "history", history.Key(file), v.ID+".md"), text)
}

func TestUJVersionSittingOpensToEachSaveAndSearchFindsAnyOfThem(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"trip.md": "# Trip\n\nThe river is wide. mango\n"})
	file := filepath.Join(dir, "trip.md")
	now := time.Now()
	keepSave(t, home, file, "# Trip\n\nThe river is wide. kiwi\n", now.Add(-12*time.Minute))
	keepSave(t, home, file, "# Trip\n\nThe river is wide. lemon\n", now.Add(-6*time.Minute))
	tm := start(t, launch{home: home, dir: dir, args: []string{"trip.md"}, cols: 200, rows: 34, env: noGit, config: autosaveOff})
	tm.WaitFor("The river is wide. mango")
	runCompare(tm, "previous version", "Compare with Previous Version")
	tm.WaitFor("2 saves (Tab)")
	if n := savedRows(tm.Screen()); n != 1 {
		t.Fatalf("the sitting shows %d saved rows before it is opened:\n%s", n, tm.Screen().Text())
	}
	tm.Press("tab")
	tm.WaitForFunc("each save in the sitting", func(s *rig.Screen) bool { return savedRows(s) == 2 })
	tm.Press("tab")
	tm.WaitForFunc("the sitting closed again", func(s *rig.Screen) bool { return savedRows(s) == 1 })
	tm.Type("kiwi")
	tm.WaitForFunc("the older save that had the word", func(s *rig.Screen) bool { return savedRows(s) == 2 })
	tm.Press("down", "enter")
	s := tm.WaitFor("→ Now")
	if !s.Contains("kiwi") {
		t.Fatalf("compare with the older save in the sitting:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("→ Now")
	quit(t, tm)
}
