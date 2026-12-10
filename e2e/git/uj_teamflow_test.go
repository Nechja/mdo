package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

type team struct {
	*sandbox
	remote   string
	mate     string
	mateName string
}

func newTeam(t *testing.T, mateName string, files map[string]string) *team {
	t.Helper()
	s := newSandbox(t)
	seed := filepath.Join(s.root, "seed")
	s.gitIn(s.root, "init", "-q", seed)
	for name, content := range files {
		harness.WriteFile(t, filepath.Join(seed, name), content)
	}
	s.gitIn(seed, "add", "-A")
	s.gitIn(seed, "commit", "-qm", "Shared notes")
	remote := filepath.Join(s.root, "shared.git")
	s.gitIn(s.root, "clone", "-q", "--bare", seed, remote)
	s.gitIn(s.root, "clone", "-q", remote, s.dir)
	mate := filepath.Join(s.root, "mate")
	s.gitIn(s.root, "clone", "-q", remote, mate)
	return &team{sandbox: s, remote: remote, mate: mate, mateName: mateName}
}

func (tm *team) mateCommits(message string, files map[string]string) {
	tm.t.Helper()
	for name, content := range files {
		harness.WriteFile(tm.t, filepath.Join(tm.mate, name), content)
	}
	tm.gitIn(tm.mate, "add", "-A")
	tm.gitIn(tm.mate, "-c", "user.name="+tm.mateName, "commit", "-qm", message)
}

func (tm *team) myCommit(message string, files map[string]string) {
	tm.t.Helper()
	for name, content := range files {
		tm.write(name, content)
	}
	tm.git("add", "-A")
	tm.git("commit", "-qm", message)
}

func remoteLog(tm *team) string {
	return tm.gitIn(tm.root, "--git-dir", tm.remote, "log", "--format=%s", "main")
}

func TestUJForcePushIsDetectedAndOnlyMyCommitsAreKept(t *testing.T) {
	t.Parallel()
	for _, mate := range []string{"Tomás", "Priya Raman"} {
		t.Run(mate, func(t *testing.T) {
			t.Parallel()
			s := newTeam(t, mate, map[string]string{"runbook.md": "# Runbook\n"})
			s.mateCommits("add creds", map[string]string{"secret.md": "password: hunter2\n"})
			s.gitIn(s.mate, "push", "-q")
			s.git("pull", "-q", "--ff-only")
			s.myCommit("my steps", map[string]string{"steps.md": "1. restart\n"})
			s.gitIn(s.mate, "reset", "-q", "--hard", "HEAD~1")
			s.mateCommits("runbook fix", map[string]string{"runbook.md": "# Runbook\n\nfixed\n"})
			s.gitIn(s.mate, "push", "-qf")
			tm := s.open("runbook.md", harness.Launch{Cols: 140})
			waitStatus(tm, "main")
			runPalette(tm, "Git: Pull")
			sc := tm.WaitFor(mate + " rewrote main")
			for _, want := range []string{"Use Theirs and Keep My Commits", "Merge Anyway", "is no longer there"} {
				if !sc.Contains(want) {
					t.Fatalf("rewrite dialog lacks %q:\n%s", want, sc.Text())
				}
			}
			clickLast(tm, "Use Theirs and Keep My Commits")
			waitGit(t, "only my commit replayed on theirs", func() bool {
				log := s.git("log", "--format=%s")
				return strings.Contains(log, "my steps") && strings.Contains(log, "runbook fix") && !strings.Contains(log, "add creds")
			}, tm)
			if _, err := os.Stat(filepath.Join(s.dir, "secret.md")); !os.IsNotExist(err) {
				t.Fatal("the removed file came back")
			}
			tm.WaitFor("fixed")
		})
	}
}

func TestUJPullNeverSavesAndOpenNotesGoThroughTheChangedFlow(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Tomás", map[string]string{"oncall.md": "# On call\n\nmonday\n", "other.md": "x\n"})
	s.mateCommits("tuesday", map[string]string{"oncall.md": "# On call\n\nmonday\ntuesday\n"})
	s.gitIn(s.mate, "push", "-q")
	tm := s.open("oncall.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("my unsaved line")
	runPalette(tm, "Git: Pull")
	tm.WaitFor("Pulled 1 note from Tomás")
	tm.WaitFor("File changed on disk")
	if got := s.read("oncall.md"); got != "# On call\n\nmonday\ntuesday\n" {
		t.Fatalf("pull saved or lost the file: %q", got)
	}
	if strings.Contains(tm.Screen().Text(), "would be overwritten") {
		t.Fatalf("pull failed on unsaved edits:\n%s", tm.Screen().Text())
	}
	tm.ClickText("Merge Both")
	tm.WaitFor("tuesday")
	tm.WaitFor("my unsaved line")
}

func TestUJDivergedPullOffersMergeAndARejectedPushOffersSync(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Noor", map[string]string{"plan.md": "# Plan\n"})
	s.mateCommits("their note", map[string]string{"theirs.md": "theirs\n"})
	s.gitIn(s.mate, "push", "-q")
	s.myCommit("my note", map[string]string{"mine.md": "mine\n"})
	tm := s.open("plan.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Push")
	sc := tm.WaitFor("Sync to bring them in")
	if sc.Contains("terminal") {
		t.Fatalf("still sends people to a terminal:\n%s", sc.Text())
	}
	clickLast(tm, "Sync")
	tm.WaitFor("both have new")
	if strings.Contains(tm.Screen().Text(), "terminal") {
		t.Fatalf("diverged advice mentions a terminal:\n%s", tm.Screen().Text())
	}
	clickLast(tm, "Merge Their Changes")
	waitGit(t, "merged and pushed", func() bool {
		log := remoteLog(s)
		return strings.Contains(log, "my note") && strings.Contains(log, "their note")
	}, tm)
	tm.WaitFor("Pushed.")
	tm.WaitGone("Sync to bring them in")
}

func cherryConflict(t *testing.T) *sandbox {
	s := newRepo(t, map[string]string{"cfg.toml": "a = 1\nport = 80\nz = 9\n"})
	s.git("switch", "-qc", "hotfix")
	s.write("cfg.toml", "a = 1\nport = 8080\nz = 9\n")
	s.git("-c", "user.name=Noor", "commit", "-qam", "bump port")
	s.git("switch", "-q", "main")
	s.write("cfg.toml", "a = 1\nport = 443\nz = 9\n")
	s.git("commit", "-qam", "tls")
	if _, err := s.gitTry("cherry-pick", "hotfix"); err == nil {
		t.Fatal("cherry-pick did not conflict")
	}
	return s
}

func TestUJCherryPickConflictHasOneInProgressRowAndLensKeys(t *testing.T) {
	t.Parallel()
	s := cherryConflict(t)
	tm := s.open("cfg.toml", harness.Launch{Cols: 160, Rows: 32})
	sc := tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	if got := statusLine(sc); !strings.Contains(got, "Cherry-picking “bump port” · 1 conflict") {
		t.Fatalf("status %q", got)
	}
	if !sc.Contains("theirs (Noor, picked “bump port”)") || !sc.Contains("yours (main)") {
		t.Fatalf("lens does not name the sides:\n%s", sc.Text())
	}
	runPalette(tm, "Git: Push")
	tm.WaitFor("Finish the cherry-pick first")
	tm.Press("ctrl+alt+g")
	sc = tm.WaitFor("Continue · Skip · Abort")
	if !sc.Contains("Cherry-pick in progress") {
		t.Fatalf("no generic in-progress row:\n%s", sc.Text())
	}
	tm.Press("esc")
	gotoLine(tm, "2")
	tm.Press("u")
	tm.WaitGone("<<<<<<<")
	tm.WaitFor("port = 8080")
	if tm.Screen().Contains("uport") {
		t.Fatalf("u was typed into the note:\n%s", tm.Screen().Text())
	}
	tm.Press("ctrl+s")
	tm.WaitFor("Staged Changes")
	tm.ClickText("Continue")
	waitGit(t, "the cherry-pick committed", func() bool {
		return strings.Contains(s.git("log", "-1", "--format=%s"), "bump port") && s.read("cfg.toml") == "a = 1\nport = 8080\nz = 9\n"
	}, tm)
	waitStatus(tm, "Cherry-pick finished")
	tm.WaitGone("Cherry-pick in progress")
}

func TestUJRebaseLensKeepsYourCommitAndPushWaits(t *testing.T) {
	t.Parallel()
	s := rebasing(t)
	tm := s.open("a.md", harness.Launch{Cols: 160, Rows: 32})
	sc := tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	if got := statusLine(sc); !strings.Contains(got, "Rebasing topic 1/1 · 1 conflict") || strings.Contains(got, "detached") {
		t.Fatalf("status %q", got)
	}
	if !sc.Contains("your commit “theirs”") || !sc.Contains("being rebased onto") {
		t.Fatalf("rebase lens does not explain the sides:\n%s", sc.Text())
	}
	runPalette(tm, "Git: Push")
	tm.WaitFor("Finish the rebase first")
	gotoLine(tm, "3")
	tm.Press("k")
	tm.WaitFor("kmine")
	tm.Press("ctrl+z")
	tm.WaitGone("kmine")
	gotoLine(tm, "2")
	tm.Press("k")
	tm.WaitGone("<<<<<<<")
	tm.Press("ctrl+s")
	waitGit(t, "k kept your commit in a rebase", func() bool { return s.read("a.md") == "top\ntheirs\nend\n" }, tm)
	runPalette(tm, "Git: Continue Rebase")
	waitGit(t, "the rebase finished", func() bool { return rebaseDone(s) }, tm)
	waitStatus(tm, "Rebase finished")
}

func TestUJLensComesBackAfterUndoWithoutSaving(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{Cols: 140})
	tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	gotoLine(tm, "2")
	tm.Press("home")
	tm.Type("x")
	tm.WaitGone("Keep Yours · Use Theirs")
	tm.Press("ctrl+z")
	tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	if !strings.Contains(statusLine(tm.Screen()), "1 conflict") {
		t.Fatalf("conflict count gone: %q", statusLine(tm.Screen()))
	}
}

func TestUJResolveOffersCompareYoursAndTheirs(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{Cols: 140})
	sc := tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	x, y, _ := sc.Find("<<<<<<< HEAD")
	tm.Click(x+2, y)
	tm.WaitFor("Resolve Conflict")
	tm.Type("compare")
	tm.WaitFor("Compare Yours and Theirs")
	tm.Press("enter")
	sc = tm.WaitFor("u theirs")
	if !sc.Contains("theirs (Ada Tester, topic)") || !sc.Contains("yours (main)") {
		t.Fatalf("compare view does not name the sides:\n%s", sc.Text())
	}
	tm.Press("u")
	tm.WaitGone("u theirs")
	tm.WaitGone("<<<<<<<")
	tm.Press("ctrl+s")
	waitGit(t, "theirs kept", func() bool { return s.read("a.md") == "top\ntheirs\nend\n" }, tm)
}

func TestUJTerminalMergeReloadsConflictedNotesWithoutTheChangedDialog(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "top\nshared\nend\n", "b.md": "b\n"})
	s.git("switch", "-qc", "topic")
	s.write("a.md", "top\ntheirs\nend\n")
	s.write("b.md", "b theirs\n")
	s.git("commit", "-qam", "theirs")
	s.git("switch", "-q", "main")
	s.write("a.md", "top\nmine\nend\n")
	s.write("b.md", "b mine\n")
	s.git("commit", "-qam", "mine")
	tm := s.start(harness.Launch{Args: []string{".", "a.md", "b.md"}, Cols: 140})
	tm.WaitFor("b mine")
	tm.Press("ctrl+end")
	tm.Type(" unsaved")
	if _, err := s.gitTry("merge", "-q", "topic"); err == nil {
		t.Fatal("merge did not conflict")
	}
	tm.WaitFor("File changed on disk", 15*time.Second)
	sc := tm.Screen()
	if sc.Contains("Merge Both") {
		t.Fatalf("offers Merge Both on conflict markers:\n%s", sc.Text())
	}
	tm.Press("esc")
	tm.ClickText("a.md")
	tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	if tm.Screen().Contains("Reloaded a.md — changed outside MDO") {
		t.Fatalf("a toast instead of the lens:\n%s", tm.Screen().Text())
	}
}

func TestUJCommitAllListsFilesAndLeavesTheFolderSettingsOut(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	s.write("a.md", "a2\n")
	s.write("notes/new.md", "new\n")
	s.write(".mdo", "[notes]\n")
	tm := s.open("a.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main ●3")
	openPanel(tm)
	tm.Type("Weekly notes")
	tm.Press("enter")
	sc := tm.WaitFor("Nothing Staged")
	for _, want := range []string{"Commit 2 files: a.md, notes/new.md?", "(folder settings) is left out"} {
		if !sc.Contains(want) {
			t.Fatalf("dialog lacks %q:\n%s", want, sc.Text())
		}
	}
	tm.ClickText("Commit All")
	tm.WaitFor("Committed.")
	waitGit(t, "only the listed files committed", func() bool {
		return strings.TrimSpace(s.git("status", "--porcelain")) == "?? .mdo"
	}, tm)
	if files := s.git("show", "--name-only", "--format=", "HEAD"); strings.Contains(files, ".mdo") {
		t.Fatalf(".mdo swept in: %q", files)
	}
}

func TestUJAfterAPullUndoWarnsAndVersionsNameTheTeammate(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Tomás", map[string]string{"handover.md": "# Handover\n\nall quiet\n"})
	s.mateCommits("pager note", map[string]string{"handover.md": "# Handover\n\nall quiet\npager rotated\n"})
	s.gitIn(s.mate, "push", "-q")
	tm := s.open("handover.md", harness.Launch{Cols: 160, Rows: 30})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Pull")
	tm.WaitFor("Pulled 1 note from Tomás")
	tm.WaitFor("View Changes")
	tm.WaitFor("pager rotated")
	tm.Press("ctrl+z")
	tm.WaitFor("This undoes Tomás’s pulled change")
	tm.ClickText("Keep It")
	tm.WaitGone("This undoes")
	if !tm.Screen().Contains("pager rotated") {
		t.Fatalf("Keep It undid the change:\n%s", tm.Screen().Text())
	}
	runPalette(tm, "Edit: Compare with Previous Version")
	sc := tm.WaitFor("before Tomás’s changes (pulled)")
	if !sc.Contains("· Shared notes · Ada Tester") {
		t.Fatalf("git versions do not name the author:\n%s", sc.Text())
	}
}

func TestUJPullOnOpenSaysWhatCameIn(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Ana", map[string]string{"log.md": "# Log\n"})
	s.mateCommits("two notes", map[string]string{"a.md": "a\n", "b.md": "b\n"})
	s.gitIn(s.mate, "push", "-q")
	tm := s.open("log.md", harness.Launch{Cols: 140, Config: gitConfig + "[plugins.git]\npull_on_open = true\n"})
	tm.WaitFor("Pulled 2 notes from Ana", 15*time.Second)
}

func TestUJPeriodicFetchShowsWaitingCommits(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Ana", map[string]string{"log.md": "# Log\n"})
	tm := s.open("log.md", harness.Launch{Cols: 140, Config: gitConfig + "[plugins.git]\nfetch_every_minutes = 1\n"})
	waitStatus(tm, "main")
	s.mateCommits("one", map[string]string{"a.md": "a\n"})
	s.mateCommits("two", map[string]string{"b.md": "b\n"})
	s.gitIn(s.mate, "push", "-q")
	tm.WaitForFunc("↓2 in the status bar", func(sc *rig.Screen) bool { return strings.Contains(statusLine(sc), "↓2") }, 20*time.Second)
	if got := s.read("log.md"); got != "# Log\n" {
		t.Fatalf("fetch changed files: %q", got)
	}
}

func TestUJStaleErrorToastsLeaveOnceTheOperationWorks(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Noor", map[string]string{"plan.md": "# Plan\n"})
	s.mateCommits("theirs", map[string]string{"t.md": "t\n"})
	s.gitIn(s.mate, "push", "-q")
	s.myCommit("mine", map[string]string{"m.md": "m\n"})
	tm := s.open("plan.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Push")
	tm.WaitFor("Sync to bring them in")
	s.gitIn(s.mate, "fetch", "-q")
	s.git("pull", "-q", "--no-rebase", "--no-edit")
	runPalette(tm, "Git: Push")
	tm.WaitFor("Pushed.")
	tm.WaitGone("Sync to bring them in")
}

func TestUJCheckoutOfUntouchedNotesGivesOneSummary(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a main\n", "b.md": "b main\n", "c.md": "c main\n"})
	s.git("switch", "-qc", "other")
	s.write("a.md", "a other\n")
	s.write("b.md", "b other\n")
	s.git("commit", "-qam", "other")
	s.git("switch", "-q", "main")
	tm := s.start(harness.Launch{Args: []string{".", "a.md", "b.md"}, Cols: 140})
	tm.WaitFor("b main")
	s.git("switch", "-q", "other")
	tm.WaitFor("Reloaded 2 files that changed outside MDO", 15*time.Second)
	if tm.Screen().Contains("Reloaded b.md — changed outside MDO") || tm.Screen().Contains("Reloaded a.md — changed outside MDO") {
		t.Fatalf("one toast per untouched file:\n%s", tm.Screen().Text())
	}
}

func starterRemote(t *testing.T, s *sandbox) string {
	t.Helper()
	remote := filepath.Join(s.root, "notes.git")
	s.gitIn(s.root, "init", "-q", "--bare", remote)
	made := filepath.Join(s.root, "made-online")
	s.gitIn(s.root, "clone", "-q", remote, made)
	harness.WriteFile(t, filepath.Join(made, "README.md"), "# notes\n")
	harness.WriteFile(t, filepath.Join(made, "LICENSE"), "MIT\n")
	harness.WriteFile(t, filepath.Join(made, ".gitignore"), "*.log\n")
	s.gitIn(made, "add", "-A")
	s.gitIn(made, "-c", "user.name=Web Flow", "commit", "-qm", "Initial commit")
	s.gitIn(made, "push", "-q", "origin", "HEAD:main")
	return remote
}

func copyBackupTo(tm *rig.Term, url string) {
	runPalette(tm, "Backup: Copy Backup to Another Place")
	tm.WaitFor("e.g. https://github.com/you/notes.git")
	tm.Type(url)
	tm.Press("enter")
}

func TestUJCopyBackupIntoARepositoryMadeWithAReadme(t *testing.T) {
	t.Parallel()
	s := mdoRepo(t, map[string]string{"a.md": "# A\n", ".gitignore": "exports/\n"})
	remote := starterRemote(t, s)
	tm := s.open("a.md", harness.Launch{Cols: 140, Config: gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n" + backedUp(s.dir)})
	waitStatus(tm, "Backed up")
	copyBackupTo(tm, remote)
	sc := tm.WaitFor("Keep Its Files Too?", 20*time.Second)
	for _, want := range []string{"README.md", "LICENSE", "yours is kept"} {
		if !sc.Contains(want) {
			t.Fatalf("confirm lacks %q:\n%s", want, sc.Text())
		}
	}
	if sc.Contains("non-fast-forward") || sc.Contains("rejected") {
		t.Fatalf("raw git words:\n%s", sc.Text())
	}
	clickLast(tm, "Keep Both and Copy")
	tm.WaitFor("Your notes are copied there", 20*time.Second)
	got := s.gitIn(s.root, "--git-dir", remote, "log", "--format=%s", "main")
	if !strings.Contains(got, "Start backup") || !strings.Contains(got, "Initial commit") {
		t.Fatalf("remote history %q", got)
	}
	if s.read("README.md") != "# notes\n" || s.read(".gitignore") != "exports/\n" {
		t.Fatalf("files after keeping both: README %q, .gitignore %q", s.read("README.md"), s.read(".gitignore"))
	}
	tm.Press("ctrl+end")
	tm.Type("more")
	tm.Press("ctrl+s")
	waitGit(t, "backups go on after the merge", func() bool {
		return strings.Contains(s.git("log", "-1", "--format=%an %s"), "MDO backup") && strings.Contains(s.git("log", "-1", "--name-only", "--format="), "a.md")
	}, tm)
	if tm.Screen().Contains("Backup is paused") {
		t.Fatalf("backup paused:\n%s", tm.Screen().Text())
	}
}

func TestUJCopyBackupLeavesNoStalePlaceBehind(t *testing.T) {
	t.Parallel()
	s := mdoRepo(t, map[string]string{"a.md": "# A\n"})
	remote := starterRemote(t, s)
	tm := s.open("a.md", harness.Launch{Cols: 140, Config: gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n" + backedUp(s.dir)})
	waitStatus(tm, "Backed up")
	missing := filepath.Join(s.root, "not-made-yet.git")
	copyBackupTo(tm, missing)
	tm.WaitFor("Could not copy your notes there", 20*time.Second)
	waitGit(t, "no place left behind", func() bool { return strings.TrimSpace(s.git("remote")) == "" }, tm)
	copyBackupTo(tm, remote)
	tm.WaitFor("Keep Its Files Too?", 20*time.Second)
	clickLast(tm, "Cancel")
	waitGit(t, "no place left after cancel", func() bool { return strings.TrimSpace(s.git("remote")) == "" }, tm)
	s.gitIn(s.root, "init", "-q", "--bare", missing)
	copyBackupTo(tm, missing)
	tm.WaitFor("Your notes are copied there", 20*time.Second)
	if got := strings.TrimSpace(s.git("remote", "get-url", "origin")); got != missing {
		t.Fatalf("origin %q", got)
	}
}

func searchPreferences(tm *rig.Term, query string) {
	tm.Press("shift+f9")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.Press("ctrl+f", "ctrl+a")
	tm.Type(query)
	tm.WaitFor(query)
}

func TestUJShowGitToolsOnlyWhereItChangesSomething(t *testing.T) {
	t.Parallel()
	backup := mdoRepo(t, map[string]string{"memo.md": "# Memo\n"})
	tm := backup.open("memo.md", harness.Launch{Cols: 140, Config: gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n" + backedUp(backup.dir)})
	waitStatus(tm, "Backed up")
	searchPreferences(tm, "git tools")
	tm.WaitFor("Show Git tools")
	people := newRepo(t, map[string]string{"memo.md": "# Memo\n"})
	tm = people.open("memo.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	searchPreferences(tm, "git tools")
	tm.WaitFor("Nothing matches “git tools”")
	tm.ExpectNoText("Show Git tools")
}

func pressButton(tm *rig.Term, label, gone string) {
	for range 5 {
		clickLast(tm, label)
		for range 20 {
			if !tm.Screen().Contains(gone) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
}
