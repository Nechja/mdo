package git_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func rowOf(sc *rig.Screen, text string) (string, int) {
	_, y, ok := sc.Find(text)
	if !ok {
		return "", -1
	}
	return sc.Line(y), y
}

func TestUJRebaseLensLabelsSitOnTheBlocksTheyDescribe(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ base, upstream, commit string }{
		{"port = 80", "port = 8443 # from main", "port = 9000 # from my feature"},
		{"Título: borrador", "Título: versión del equipo", "Título: mi versión"},
	} {
		t.Run(c.commit, func(t *testing.T) {
			t.Parallel()
			s := newRepo(t, map[string]string{"cfg.md": "top\n" + c.base + "\nend\n"})
			s.git("switch", "-qc", "feature")
			s.write("cfg.md", "top\n"+c.commit+"\nend\n")
			s.git("commit", "-qam", "feature work")
			s.git("switch", "-q", "main")
			s.write("cfg.md", "top\n"+c.upstream+"\nend\n")
			s.git("commit", "-qam", "main work")
			s.git("switch", "-q", "feature")
			if _, err := s.gitTry("rebase", "-q", "main"); err == nil {
				t.Fatal("rebase did not conflict")
			}
			tm := s.open("cfg.md", harness.Launch{Cols: 200, Rows: 30})
			sc := tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
			start, startY := rowOf(sc, "<<<<<<<")
			_, endY := rowOf(sc, ">>>>>>>")
			if startY < 0 || endY < 0 {
				t.Fatalf("no markers:\n%s", sc.Text())
			}
			topBlock := sc.Line(startY + 1)
			bottomBlock := sc.Line(endY - 1)
			if !strings.Contains(topBlock, c.upstream) || !strings.Contains(bottomBlock, c.commit) {
				t.Fatalf("fixture blocks unexpected:\ntop %q\nbottom %q", topBlock, bottomBlock)
			}
			end := sc.Line(endY)
			if !strings.Contains(start, "being rebased onto") || strings.Contains(start, "your commit") {
				t.Fatalf("top block (main's %q) is not labelled theirs: %q", c.upstream, start)
			}
			if !strings.Contains(end, "your commit") || strings.Contains(end, "being rebased onto") {
				t.Fatalf("bottom block (my %q) is not labelled yours: %q", c.commit, end)
			}
			gotoLine(tm, "2")
			tm.Press("k")
			tm.WaitGone("<<<<<<<")
			tm.Press("ctrl+s")
			waitGit(t, "k kept my commit's block", func() bool { return s.read("cfg.md") == "top\n"+c.commit+"\nend\n" }, tm)
		})
	}
}

func TestUJLensIsCompactAtEightyColumns(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{Cols: 80, Rows: 24})
	sc := tm.WaitFor("k yours · u theirs · a both")
	if sc.Contains("click") {
		t.Fatalf("lens still says click:\n%s", sc.Text())
	}
	x, y, _ := sc.Find("u theirs")
	tm.Click(x+2, y)
	tm.WaitGone("<<<<<<<")
	tm.Press("ctrl+s")
	waitGit(t, "theirs kept", func() bool { return s.read("a.md") == "top\ntheirs\nend\n" }, tm)
}

func TestUJMergeWithConflictsPutsTheCursorOnTheFirstMarker(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"long.md": strings.Repeat("filler line\n", 30) + "shared\nend\n", "a.md": "a\n"})
	s.git("switch", "-qc", "topic")
	s.write("long.md", strings.Repeat("filler line\n", 30)+"theirs\nend\n")
	s.git("commit", "-qam", "topic work")
	s.git("switch", "-q", "main")
	s.write("long.md", strings.Repeat("filler line\n", 30)+"mine\nend\n")
	s.git("commit", "-qam", "main work")
	tm := s.open("a.md", harness.Launch{Cols: 140, Rows: 24})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Merge Branch Into Current…")
	tm.WaitFor("Merge Into main")
	tm.Type("topic")
	tm.Press("enter")
	tm.WaitFor("Merge topic into main?")
	tm.Press("enter")
	waitStatus(tm, "Ln 31,")
	tm.Press("u")
	tm.WaitGone("<<<<<<<")
	tm.Press("ctrl+s")
	waitGit(t, "theirs kept", func() bool { return strings.HasSuffix(s.read("long.md"), "theirs\nend\n") }, tm)
}
