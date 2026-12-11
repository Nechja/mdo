package git_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

var stepFiles = []string{"a.ts", "b.ts", "c.ts", "d.ts", "e.ts"}

func bigSource(name string) string {
	var b strings.Builder
	for i := range 4000 {
		fmt.Fprintf(&b, "export const %s%d = %d;\n", strings.TrimSuffix(name, ".ts"), i, i)
	}
	return b.String()
}

func stepRepo(t *testing.T) (*sandbox, map[string]string) {
	t.Helper()
	files := map[string]string{}
	for _, name := range stepFiles {
		files[name] = bigSource(name)
	}
	s := newRepo(t, files)
	return s, files
}

const stepConfig = "theme = \"" + darkTheme + "\"\n[autosave]\nmode = \"after-delay\"\ndelay_ms = 100\n"

func expectUntouched(t *testing.T, s *sandbox, want map[string]string) {
	t.Helper()
	time.Sleep(400 * time.Millisecond)
	for name, content := range want {
		if got := s.read(name); got != content {
			t.Fatalf("%s changed on disk while stepping through diffs", name)
		}
	}
}

func TestUJRapidNextFileFromOpenChangesNeverTypesIntoTheEditor(t *testing.T) {
	t.Parallel()
	s, _ := stepRepo(t)
	edited := map[string]string{}
	for _, name := range stepFiles {
		edited[name] = strings.Replace(bigSource(name), " = 7;", " = 70;", 1)
		s.write(name, edited[name])
	}
	tm := s.open("a.ts", harness.Launch{Cols: 160, Rows: 30, Config: stepConfig})
	waitStatus(tm, "main ●5")
	runPalette(tm, "Git: Open Changes")
	sc := tm.WaitFor("a.ts · Last commit → Now")
	if !sc.Contains("file 1 of 5") {
		t.Fatalf("overlay lacks the file position:\n%s", sc.Text())
	}
	tm.Type("]]]")
	sc = tm.WaitFor("d.ts · Last commit → Now")
	if !sc.Contains("file 4 of 5") {
		t.Fatalf("three presses should land on file 4:\n%s", sc.Text())
	}
	expectUntouched(t, s, edited)
	tm.Press("esc")
	tm.WaitGone("d.ts · Last commit → Now")
	tm.ExpectNoText("]]")
	expectUntouched(t, s, edited)
}

func TestUJRapidNextFileFromCompareWithBranchStepsEveryPress(t *testing.T) {
	t.Parallel()
	s, _ := stepRepo(t)
	s.git("switch", "-q", "-c", "feature")
	edited := map[string]string{}
	for _, name := range stepFiles {
		edited[name] = strings.Replace(bigSource(name), " = 7;", " = 70;", 1)
		s.write(name, edited[name])
	}
	s.git("commit", "-qam", "Review me")
	tm := s.open("a.ts", harness.Launch{Cols: 160, Rows: 30, Config: stepConfig})
	waitStatus(tm, "feature")
	runPalette(tm, "Git: Compare with Branch")
	tm.WaitFor("Base branch")
	tm.Press("enter")
	tm.WaitFor("Compare: main → feature")
	tm.Press("enter")
	tm.WaitFor("a.ts · main → feature")
	tm.Type("]]]")
	sc := tm.WaitFor("d.ts · main → feature")
	if !sc.Contains("file 4 of 5") {
		t.Fatalf("three presses should land on file 4:\n%s", sc.Text())
	}
	tm.Type("]]")
	tm.WaitFor("End of review · ] starts over")
	tm.Type("]")
	tm.WaitFor("a.ts · main → feature")
	expectUntouched(t, s, edited)
	if got := s.git("status", "--porcelain"); got != "" {
		t.Fatalf("stepping changed the work tree: %q", got)
	}
}

func TestUJChangesOfAPartlyStagedFileLeaveOutTheStagedPart(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("same\n", 30)
	s := newRepo(t, map[string]string{"notes.md": "top line\n" + body + "bottom line\n"})
	s.write("notes.md", "top STAGED\n"+body+"bottom line\n")
	s.git("add", "notes.md")
	s.write("notes.md", "top STAGED\n"+body+"bottom UNSTAGED\n")
	tm := s.open("notes.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Open Changes")
	sc := tm.WaitFor("notes.md · Staged → Now")
	if !sc.Contains("change 1 of 1") {
		t.Fatalf("the unstaged diff should hold only the unstaged edit:\n%s", sc.Text())
	}
	tm.Press("n")
	sc = tm.WaitFor("bottom UNSTAGED")
	if sc.Contains("top line") {
		t.Fatalf("the staged edit shows up again in the unstaged diff:\n%s", sc.Text())
	}
}
