package git_test

import (
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const discardPlan = "# Plan\n\nShip on Friday.\n\nCall the printer.\n"

func saveAnEdit(t *testing.T, s *sandbox, tm *rig.Term) {
	t.Helper()
	tm.Press("ctrl+end")
	tm.Type("Book the hall.")
	tm.Press("ctrl+s")
	waitGit(t, "edit saved", func() bool { return strings.Contains(s.read("plan.md"), "Book the hall.") }, tm)
}

func refocus(tm *rig.Term) {
	tm.Blur()
	tm.Focus()
}

func TestUJGitCheckoutAfterASaveAsksInsteadOfMerging(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"plan.md": discardPlan})
	tm := s.open("plan.md", harness.Launch{})
	tm.WaitFor("Ship on Friday.")
	saveAnEdit(t, s, tm)
	s.git("checkout", "--", "plan.md")
	refocus(tm)
	tm.WaitFor("File changed on disk", 10*time.Second)
	if got := s.read("plan.md"); got != discardPlan {
		t.Fatalf("the discard was undone on disk:\n%s", got)
	}
	tm.ClickText("Reload from disk")
	tm.WaitGone("File changed on disk")
	tm.WaitGone("Book the hall.")
	if got := s.read("plan.md"); got != discardPlan {
		t.Fatalf("reloading wrote over the discard:\n%s", got)
	}
}

func TestUJEnterOnTheDiscardPromptKeepsTheDiscard(t *testing.T) {
	t.Parallel()
	s := mdoRepo(t, map[string]string{"plan.md": discardPlan})
	tm := s.open("plan.md", harness.Launch{})
	tm.WaitFor("Ship on Friday.")
	saveAnEdit(t, s, tm)
	s.git("checkout", "--", "plan.md")
	refocus(tm)
	tm.WaitFor("put back to its git version", 10*time.Second)
	tm.WaitGone("waiting until you stop typing")
	tm.Press("enter")
	tm.WaitGone("File changed on disk")
	tm.WaitGone("Book the hall.")
	time.Sleep(500 * time.Millisecond)
	if got := s.read("plan.md"); got != discardPlan {
		t.Fatalf("Enter undid the discard:\n%s", got)
	}
}

func TestUJGitRestoreToTheStagedCopyAsks(t *testing.T) {
	t.Parallel()
	s := mdoRepo(t, map[string]string{"plan.md": discardPlan})
	staged := strings.Replace(discardPlan, "Friday", "Monday", 1)
	s.write("plan.md", staged)
	s.git("add", "plan.md")
	tm := s.open("plan.md", harness.Launch{})
	tm.WaitFor("Ship on Monday.")
	saveAnEdit(t, s, tm)
	s.git("restore", "plan.md")
	refocus(tm)
	tm.WaitFor("File changed on disk", 10*time.Second)
	if got := s.read("plan.md"); got != staged {
		t.Fatalf("the restore was undone on disk:\n%s", got)
	}
}

func TestUJOlderSyncedCopyInABackupFolderStillMerges(t *testing.T) {
	t.Parallel()
	s := mdoRepo(t, map[string]string{"plan.md": discardPlan})
	tm := s.open("plan.md", harness.Launch{})
	tm.WaitFor("Ship on Friday.")
	saveAnEdit(t, s, tm)
	s.write("plan.md", strings.Replace(discardPlan, "Friday", "Monday", 1))
	refocus(tm)
	tm.WaitFor("Merged a change from outside", 10*time.Second)
	waitGit(t, "both edits on disk", func() bool {
		got := s.read("plan.md")
		return strings.Contains(got, "Book the hall.") && strings.Contains(got, "Ship on Monday.")
	}, tm)
}

func TestUJOlderSyncedCopyEditingTheSameParagraphAsks(t *testing.T) {
	t.Parallel()
	s := mdoRepo(t, map[string]string{"plan.md": discardPlan})
	tm := s.open("plan.md", harness.Launch{})
	tm.WaitFor("Ship on Friday.")
	saveAnEdit(t, s, tm)
	outside := strings.Replace(discardPlan, "printer.", "printer today.", 1)
	s.write("plan.md", outside)
	refocus(tm)
	tm.WaitFor("File changed on disk", 10*time.Second)
	if got := s.read("plan.md"); got != outside {
		t.Fatalf("a same-paragraph merge was written without asking:\n%s", got)
	}
}

func TestUJOutsideCopyInAFolderWithPeoplesHistoryAsks(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"plan.md": discardPlan})
	tm := s.open("plan.md", harness.Launch{})
	tm.WaitFor("Ship on Friday.")
	saveAnEdit(t, s, tm)
	older := strings.Replace(discardPlan, "printer.", "printer today.", 1)
	s.write("plan.md", older)
	refocus(tm)
	tm.WaitFor("File changed on disk", 10*time.Second)
	if got := s.read("plan.md"); got != older {
		t.Fatalf("merged into a folder with people's history:\n%s", got)
	}
}
