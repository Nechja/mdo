package e2e

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

func codeChangedOnDisk(t *testing.T, name, text, theirs string, edit func(tm *rig.Term)) *rig.Term {
	t.Helper()
	dir := vaultWith(t, map[string]string{name: text})
	tm := start(t, launch{dir: dir, args: []string{name}, config: autosaveOff, cols: 160, rows: 30})
	tm.WaitFor("package main")
	edit(tm)
	writeFile(t, filepath.Join(dir, name), theirs)
	tm.Blur()
	tm.Focus()
	tm.WaitFor("File changed on disk", slowWait)
	tm.WaitGone("waiting until you stop typing")
	tm.ClickText("Merge Both")
	return tm
}

func appendToLine(tm *rig.Term, line int, text string) {
	tm.Press("ctrl+home")
	for range line - 1 {
		tm.Press("down")
	}
	tm.Press("end")
	tm.Type(text)
	tm.WaitFor(text)
}

func TestUJMergeBothOnGoCodeConflictsInsteadOfJoiningSentences(t *testing.T) {
	t.Parallel()
	code := "package main\n\nfunc f() {\n\tlog.Printf(\"saved. retrying\")\n}\n"
	theirs := strings.Replace(code, "saved.", "stored.", 1)
	tm := codeChangedOnDisk(t, "y.go", code, theirs, func(tm *rig.Term) { appendToLine(tm, 4, " // mine") })
	s := tm.WaitFor("Theirs (from disk) → Yours")
	if !s.Contains("You and someone else changed the same text") {
		t.Fatalf("no conflict reported:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Theirs (from disk) → Yours")
	s = tm.WaitFor(`log.Printf("saved. retrying") // mine`)
	if s.Contains(`"stored. retrying") // mine`) {
		t.Fatalf("code line was merged:\n%s", s.Text())
	}
	quitDiscardingAll(t, tm)
}

func TestUJKeepBothOnACodeHunkKeepsYourBlockThenTheirs(t *testing.T) {
	t.Parallel()
	code := "package main\n\nvar (\n\tA = 1\n\tB = 2\n)\n"
	theirs := strings.NewReplacer("A = 1", "A = 7", "B = 2", "B = 8").Replace(code)
	tm := codeChangedOnDisk(t, "z.go", code, theirs, func(tm *rig.Term) {
		appendToLine(tm, 4, "0")
		appendToLine(tm, 5, "0")
	})
	tm.WaitFor("You and someone else changed the same text")
	tm.WaitFor("Theirs (from disk) → Yours")
	tm.Press("a")
	tm.WaitFor("Kept both: Yours first, then Theirs")
	tm.Press("esc")
	tm.WaitGone("Theirs (from disk) → Yours")
	tm.WaitGone("You and someone else changed the same text", time.Second)
	s := tm.WaitFor("A = 7")
	var ys []int
	for _, line := range []string{"A = 10", "B = 20", "A = 7", "B = 8"} {
		_, y, ok := s.Find(line)
		if !ok {
			t.Fatalf("%q missing:\n%s", line, s.Text())
		}
		ys = append(ys, y)
	}
	for i := 1; i < len(ys); i++ {
		if ys[i] != ys[i-1]+1 {
			t.Fatalf("keep both is not yours-then-theirs block order %v:\n%s", ys, s.Text())
		}
	}
	quitDiscardingAll(t, tm)
}

func TestUJCtrlZInsideTheConflictViewUndoesTheLastPick(t *testing.T) {
	t.Parallel()
	code := "package main\n\nvar (\n\tA = 1\n\tB = 2\n)\n"
	theirs := strings.NewReplacer("A = 1", "A = 7", "B = 2", "B = 8").Replace(code)
	tm := codeChangedOnDisk(t, "u.go", code, theirs, func(tm *rig.Term) {
		appendToLine(tm, 4, "0")
		appendToLine(tm, 5, "0")
	})
	tm.WaitFor("Theirs (from disk) → Yours")
	tm.Press("u")
	tm.WaitFor("no changes")
	tm.Press("ctrl+z")
	s := tm.WaitFor("change 1 of 1")
	if !s.Contains("Theirs (from disk) → Yours") || !s.Contains("A = 10") {
		t.Fatalf("Ctrl+Z did not bring the conflict back:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Theirs (from disk) → Yours")
	s = tm.WaitFor("A = 10")
	if s.Contains("A = 7") {
		t.Fatalf("their line is still in the file:\n%s", s.Text())
	}
	quitDiscardingAll(t, tm)
}
