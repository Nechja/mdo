package git_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func historyHolds(t *testing.T, home, text string) bool {
	t.Helper()
	found := false
	_ = filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || found {
			return nil
		}
		if data, err := os.ReadFile(p); err == nil && strings.Contains(string(data), text) {
			found = true
		}
		return nil
	})
	return found
}

func worktreeStatus(s *team) string {
	return strings.TrimSpace(s.git("status", "--porcelain=v1", "--untracked-files=all"))
}

func TestUJSyncWithAutosavedEditsBringsTheirsInAndKeepsMine(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, file, start, theirs, mine, want string
	}{
		{"note", "plan.md", "# Plan\n\nIntro line.\n\nMiddle.\n\nEnd line.\n", "# Plan\n\nIntro by Noor.\n\nMiddle.\n\nEnd line.\n", "# Plan\n\nIntro line.\n\nMiddle.\n\nEnd by me.\n", "# Plan\n\nIntro by Noor.\n\nMiddle.\n\nEnd by me.\n"},
		{"code", "src/calc.py", "def a():\n    return 1\n\n\ndef b():\n    return 2\n\n\ndef c():\n    return 3\n", "def a():\n    return 10\n\n\ndef b():\n    return 2\n\n\ndef c():\n    return 3\n", "def a():\n    return 1\n\n\ndef b():\n    return 2\n\n\ndef c():\n    return 30\n", "def a():\n    return 10\n\n\ndef b():\n    return 2\n\n\ndef c():\n    return 30\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newTeam(t, "Noor", map[string]string{c.file: c.start, "other.md": "other\n"})
			s.mateCommits("their edit", map[string]string{c.file: c.theirs})
			s.gitIn(s.mate, "push", "-q")
			s.write(c.file, c.mine)
			s.write("other.md", "other, edited here\n")
			s.write("loose.txt", "a new file of mine\n")
			home := filepath.Join(s.root, "home")
			tm := s.open("other.md", harness.Launch{Home: home, Cols: 140})
			waitStatus(tm, "main")
			runPalette(tm, "Git: Sync")
			sc := tm.WaitFor("your edits kept in")
			if sc.Contains("would be overwritten") || sc.Contains("Commit them first") {
				t.Fatalf("sync asked for a commit:\n%s", sc.Text())
			}
			if got := s.read(c.file); got != c.want {
				t.Fatalf("%s after sync = %q, want %q", c.file, got, c.want)
			}
			if got := s.read("other.md"); got != "other, edited here\n" || s.read("loose.txt") != "a new file of mine\n" {
				t.Fatalf("untouched edits changed: %q", got)
			}
			if s.git("rev-parse", "HEAD") != s.git("rev-parse", "origin/main") {
				t.Fatal("not fast-forwarded to theirs")
			}
			if st := worktreeStatus(s); !strings.Contains(st, " M "+c.file) || !strings.Contains(st, "?? loose.txt") || strings.Contains(st, "UU") {
				t.Fatalf("edits were committed or staged: %q", st)
			}
			if !historyHolds(t, home, strings.TrimSpace(c.mine)) {
				t.Fatal("my text was not kept in history before syncing")
			}
		})
	}
}

func TestUJSyncOverlappingEditsBecomeMarkersResolvedInTheLens(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Priya Raman", map[string]string{"notes/meeting.md": "# Meeting\n\nBudget is 10k.\n\nNext steps.\n"})
	s.mateCommits("budget", map[string]string{"notes/meeting.md": "# Meeting\n\nBudget is 12k.\n\nNext steps.\n"})
	s.gitIn(s.mate, "push", "-q")
	s.write("notes/meeting.md", "# Meeting\n\nBudget is 15k.\n\nNext steps.\n")
	tm := s.open("notes/meeting.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Sync")
	tm.WaitFor("overlap in notes/meeting.md")
	sc := tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	if !sc.Contains("your edits") || !sc.Contains("theirs (Priya Raman (origin/main))") {
		t.Fatalf("lens does not name the sides:\n%s", sc.Text())
	}
	got := s.read("notes/meeting.md")
	if !strings.Contains(got, "<<<<<<< your edits\nBudget is 15k.\n=======\nBudget is 12k.\n>>>>>>>") {
		t.Fatalf("no markers: %q", got)
	}
	if st := worktreeStatus(s); !strings.Contains(st, "UU notes/meeting.md") {
		t.Fatalf("not shown as a conflict: %q", st)
	}
	tm.Press("k")
	tm.WaitGone("<<<<<<<")
	tm.Press("ctrl+s")
	waitGit(t, "resolved to mine, uncommitted", func() bool {
		return s.read("notes/meeting.md") == "# Meeting\n\nBudget is 15k.\n\nNext steps.\n" && worktreeStatus(s) == "M notes/meeting.md"
	}, tm)
	if s.git("rev-parse", "HEAD") != s.git("rev-parse", "origin/main") {
		t.Fatal("their commit is not in")
	}
}

func TestUJSyncMergesSentencesInNotesButNotInCode(t *testing.T) {
	t.Parallel()
	line := "Start here. Then go on."
	theirs := "Begin here. Then go on."
	mine := "Start here. Then stop."
	for _, c := range []struct {
		file     string
		wrap     func(string) string
		conflict bool
	}{
		{"guide.md", func(l string) string { return "# Guide\n\n" + l + "\n" }, false},
		{"tool.py", func(l string) string { return "def run():\n    print(\"" + l + "\")\n" }, true},
	} {
		t.Run(c.file, func(t *testing.T) {
			t.Parallel()
			s := newTeam(t, "Lin", map[string]string{c.file: c.wrap(line)})
			s.mateCommits("reword", map[string]string{c.file: c.wrap(theirs)})
			s.gitIn(s.mate, "push", "-q")
			s.write(c.file, c.wrap(mine))
			tm := s.open(c.file, harness.Launch{Cols: 140})
			waitStatus(tm, "main")
			runPalette(tm, "Git: Sync")
			if c.conflict {
				tm.WaitFor("overlap in " + c.file)
				if got := s.read(c.file); !strings.Contains(got, "<<<<<<<") {
					t.Fatalf("code merged by sentence: %q", got)
				}
				return
			}
			tm.WaitFor("your edits kept in")
			if got := s.read(c.file); got != c.wrap("Begin here. Then stop.") {
				t.Fatalf("note not merged by sentence: %q", got)
			}
		})
	}
}

func TestUJSyncKeepsMyEditWhenTheyDeletedTheFile(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Tomás", map[string]string{"draft.md": "draft\n", "keep.md": "keep\n"})
	s.gitIn(s.mate, "rm", "-q", "draft.md")
	s.gitIn(s.mate, "-c", "user.name=Tomás", "commit", "-qm", "drop draft")
	s.gitIn(s.mate, "push", "-q")
	s.write("draft.md", "draft with my late thoughts\n")
	tm := s.open("keep.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Pull")
	tm.WaitFor("kept your draft.md")
	if got := s.read("draft.md"); got != "draft with my late thoughts\n" {
		t.Fatalf("my edit lost: %q", got)
	}
	if st := worktreeStatus(s); st != "?? draft.md" {
		t.Fatalf("status %q", st)
	}
}

func TestUJSyncRefusesWhileConflictsAreOpen(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Noor", map[string]string{"a.md": "one\n"})
	s.mateCommits("two", map[string]string{"a.md": "two\n"})
	s.gitIn(s.mate, "push", "-q")
	s.write("a.md", "three\n")
	tm := s.open("a.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Sync")
	tm.WaitFor("overlap in a.md")
	s.mateCommits("four", map[string]string{"b.md": "four\n"})
	s.gitIn(s.mate, "push", "-q")
	runPalette(tm, "Git: Sync")
	tm.WaitFor("Resolve the conflicts in a.md first")
	if !strings.Contains(s.read("a.md"), "three") {
		t.Fatalf("my text lost: %q", s.read("a.md"))
	}
}

func TestUJDivergedSyncMergesInOneStepWithAPlainMessageAndPushes(t *testing.T) {
	t.Parallel()
	for _, mate := range []string{"Noor", "Seán O'Brien"} {
		t.Run(mate, func(t *testing.T) {
			t.Parallel()
			s := newTeam(t, mate, map[string]string{"plan.md": "# Plan\n\nfirst\n\nlast\n"})
			s.mateCommits("their note", map[string]string{"theirs.md": "theirs\n", "plan.md": "# Plan\n\nfirst, revised\n\nlast\n"})
			s.gitIn(s.mate, "push", "-q")
			s.myCommit("my note", map[string]string{"mine.md": "mine\n"})
			s.write("plan.md", "# Plan\n\nfirst\n\nlast, from me\n")
			tm := s.open("mine.md", harness.Launch{Cols: 140})
			waitStatus(tm, "main")
			runPalette(tm, "Git: Sync")
			waitGit(t, "merged and pushed", func() bool {
				log := remoteLog(s)
				return strings.Contains(log, "my note") && strings.Contains(log, "their note")
			}, tm)
			tm.WaitFor("Pushed.")
			if got := strings.TrimSpace(s.git("log", "-1", "--format=%s")); got != "Merge changes from "+mate {
				t.Fatalf("merge message %q", got)
			}
			if got := s.read("plan.md"); got != "# Plan\n\nfirst, revised\n\nlast, from me\n" {
				t.Fatalf("plan.md %q", got)
			}
			if st := worktreeStatus(s); st != "M plan.md" {
				t.Fatalf("my edit was committed: %q", st)
			}
		})
	}
}

func TestUJDivergedSyncWithConflictingCommitsSetsMyEditsAsideUntilTheMergeEnds(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Noor", map[string]string{"a.md": "top\nshared\nend\n", "notes.md": "n1\n\nn2\n"})
	s.mateCommits("theirs", map[string]string{"a.md": "top\ntheirs\nend\n", "notes.md": "n1 by Noor\n\nn2\n"})
	s.gitIn(s.mate, "push", "-q")
	s.myCommit("mine", map[string]string{"a.md": "top\nmine\nend\n"})
	s.write("notes.md", "n1\n\nn2 by me\n")
	tm := s.open("a.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Sync")
	tm.WaitFor("set aside")
	tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	if s.read("notes.md") != "n1 by Noor\n\nn2\n" {
		t.Fatalf("notes.md during merge %q", s.read("notes.md"))
	}
	tm.Press("u")
	tm.WaitGone("<<<<<<<")
	tm.Press("ctrl+s")
	tm.WaitFor("All conflicts resolved")
	commitMerge(tm)
	waitGit(t, "merge committed, my edit back and pushed", func() bool {
		return s.read("notes.md") == "n1 by Noor\n\nn2 by me\n" && strings.Contains(remoteLog(s), "mine")
	}, tm)
	if st := worktreeStatus(s); st != "M notes.md" {
		t.Fatalf("status %q", st)
	}
}

func TestUJSyncWithoutARemoteSaysSoPlainly(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	tm := s.open("a.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Sync")
	sc := tm.WaitFor("no remote to sync with")
	if sc.Contains("upstream") {
		t.Fatalf("jargon:\n%s", sc.Text())
	}
}

func commitMerge(tm *rig.Term) {
	runPalette(tm, "Git: Commit Merge")
	tm.WaitFor("Message")
	tm.Press("enter")
}
