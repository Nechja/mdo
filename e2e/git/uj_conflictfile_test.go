package git_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func lockfileConflict(t *testing.T, name string) *sandbox {
	t.Helper()
	base := "lockfileVersion: 9\n\na@1.0.0\n\nb@1.0.0\n\nc@1.0.0\n"
	s := newRepo(t, map[string]string{name: base, "README.md": "readme\n"})
	s.git("switch", "-qc", "deps")
	s.write(name, strings.NewReplacer("a@1.0.0", "a@2.0.0", "c@1.0.0", "c@2.0.0").Replace(base))
	s.git("commit", "-qam", "bump deps")
	s.git("switch", "-q", "main")
	s.write(name, strings.NewReplacer("a@1.0.0", "a@1.5.0", "c@1.0.0", "c@1.5.0").Replace(base))
	s.git("commit", "-qam", "other bump")
	if _, err := s.gitTry("merge", "-q", "deps"); err == nil {
		t.Fatal("merge did not conflict")
	}
	return s
}

func TestUJUseTheirsForWholeFileResolvesEveryBlockAndHintsTheLockTool(t *testing.T) {
	t.Parallel()
	for name, tool := range map[string]string{"pnpm-lock.yaml": "pnpm install", "Cargo.lock": "cargo update", "go.sum": "go mod tidy"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := lockfileConflict(t, name)
			tm := s.open(name, harness.Launch{Cols: 200})
			sc := tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
			if !sc.Contains("then run " + tool) {
				t.Fatalf("no lockfile hint for %s:\n%s", name, sc.Text())
			}
			runPalette(tm, "Git: Use Theirs for Whole File")
			tm.WaitGone("<<<<<<<")
			tm.Press("ctrl+s")
			waitGit(t, "theirs everywhere", func() bool {
				got := s.read(name)
				return strings.Contains(got, "a@2.0.0") && strings.Contains(got, "c@2.0.0") && !strings.Contains(got, "1.5.0")
			}, tm)
		})
	}
}

func TestUJKeepYoursForWholeFileInARebaseKeepsMyCommit(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"cfg.md": "x = 1\n\nmid\n\ny = 1\n"})
	s.git("switch", "-qc", "feature")
	s.write("cfg.md", "x = 7 # mine\n\nmid\n\ny = 7 # mine\n")
	s.git("commit", "-qam", "my values")
	s.git("switch", "-q", "main")
	s.write("cfg.md", "x = 2 # main\n\nmid\n\ny = 2 # main\n")
	s.git("commit", "-qam", "main values")
	s.git("switch", "-q", "feature")
	if _, err := s.gitTry("rebase", "-q", "main"); err == nil {
		t.Fatal("rebase did not conflict")
	}
	tm := s.open("cfg.md", harness.Launch{Cols: 160})
	tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	runPalette(tm, "Git: Keep Yours for Whole File")
	tm.WaitGone("<<<<<<<")
	tm.Press("ctrl+s")
	waitGit(t, "my commit's values kept", func() bool { return s.read("cfg.md") == "x = 7 # mine\n\nmid\n\ny = 7 # mine\n" }, tm)
}

func TestUJWholeFileChoiceFromTheSourceControlRow(t *testing.T) {
	t.Parallel()
	s := lockfileConflict(t, "package-lock.json")
	tm := s.open("README.md", harness.Launch{Cols: 140})
	waitStatus(tm, "1 conflict")
	tm.Press("ctrl+alt+g")
	sc := tm.WaitFor("Resolve Conflicts")
	all := sc.FindAll("package-lock.json")
	tm.RightClick(all[0].X+2, all[0].Y)
	tm.WaitFor("Use Theirs for Whole File")
	tm.ClickText("Use Theirs for Whole File")
	waitGit(t, "resolved and staged", func() bool {
		st := s.git("status", "--porcelain")
		return strings.Contains(s.read("package-lock.json"), "a@2.0.0") && !strings.Contains(s.read("package-lock.json"), "<<<<<<<") && strings.Contains(st, "M  package-lock.json")
	}, tm)
}

func TestUJConflictCommandsStayOutOfThePaletteWithoutAConflict(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	tm := s.open("a.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("keep yours")
	tm.WaitForFunc("palette filtered", func(sc *rig.Screen) bool { return sc.Contains("keep yours") })
	for _, title := range []string{"Git: Keep Yours", "Git: Use Theirs for Whole File", "Git: Resolve Conflict"} {
		if strings.Contains(tm.Screen().Text(), title) {
			t.Fatalf("%q shown without a conflict:\n%s", title, tm.Screen().Text())
		}
	}
}
