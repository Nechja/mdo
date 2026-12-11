package git_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJSavingAFileWithNoMarkersLeftMarksItResolved(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "1 conflict")
	tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	runPalette(tm, "Git: Use Theirs")
	tm.WaitGone("<<<<<<<")
	tm.WaitFor("save to mark it resolved")
	tm.ExpectNoText("Mark Resolved")
	tm.Press("ctrl+s")
	waitGit(t, "the file staged as resolved", func() bool {
		return strings.HasPrefix(s.git("status", "--porcelain"), "M  a.md")
	}, tm)
	tm.WaitFor("All conflicts resolved")
	tm.WaitForFunc("no conflict in the status bar", func(sc *rig.Screen) bool { return !strings.Contains(statusLine(sc), "conflict") })
	commitMerge(tm)
	waitGit(t, "the merge committed", func() bool { return !mergeHead(s) }, tm)
}

func TestUJCommitMergeOffersToMarkFilesResolvedElsewhere(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	s.write("a.md", "top\nmine\ntheirs\nend\n")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	tm.WaitForFunc("no conflict counted", func(sc *rig.Screen) bool { return !strings.Contains(statusLine(sc), "conflict") })
	harness.ClickMenu(t, tm, "Git")
	sc := tm.WaitFor("Commit Merge")
	for _, want := range []string{"Abort Merge", "Resolve Conflict…"} {
		if !sc.Contains(want) {
			t.Fatalf("Git menu lacks %q while merging:\n%s", want, sc.Text())
		}
	}
	tm.ClickText("Commit Merge")
	tm.WaitFor("Mark 1 file resolved and commit?")
	tm.Press("enter")
	tm.WaitFor("Merge branch 'topic'")
	tm.Press("enter")
	waitGit(t, "the merge committed", func() bool { return !mergeHead(s) }, tm)
	if got := s.git("show", "HEAD:a.md"); got != "top\nmine\ntheirs\nend\n" {
		t.Fatalf("merge committed %q", got)
	}
}
