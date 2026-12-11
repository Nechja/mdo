package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJSyncAfterRebasingAPushedBranchOffersToReplaceTheServerCopy(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Kai", map[string]string{"app.ts": "export const a = 1\n"})
	s.git("switch", "-qc", "feature/login")
	s.myCommit("login form", map[string]string{"login.ts": "form\n"})
	s.myCommit("login api", map[string]string{"api.ts": "api\n"})
	s.git("push", "-qu", "origin", "feature/login")
	s.mateCommits("main moves", map[string]string{"app.ts": "export const a = 2\n"})
	s.gitIn(s.mate, "push", "-q")
	s.git("fetch", "-q")
	s.git("rebase", "-q", "origin/main")
	tm := s.open("app.ts", harness.Launch{Cols: 140})
	waitStatus(tm, "feature/login")
	runPalette(tm, "Git: Sync")
	sc := tm.WaitFor("rebased feature/login after pushing it")
	if !sc.Contains("Replace the Server Copy") || !sc.Contains("Merge Anyway") {
		t.Fatalf("no replace offer:\n%s", sc.Text())
	}
	pressButton(tm, "Replace the Server Copy", "after pushing it")
	waitGit(t, "the server copy replaced", func() bool {
		return s.gitIn(s.root, "--git-dir", s.remote, "rev-parse", "feature/login") == s.git("rev-parse", "HEAD")
	}, tm)
	tm.WaitFor("Replaced the server copy")
	if n := strings.Count(s.git("log", "--format=%s", "origin/feature/login"), "login form"); n != 1 {
		t.Fatalf("old copies came back: %d", n)
	}
}

func TestUJSyncDoesNotOfferReplaceWhenATeammateAddedARealCommit(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Kai", map[string]string{"app.ts": "export const a = 1\n"})
	s.git("switch", "-qc", "feature/x")
	s.myCommit("x one", map[string]string{"x.ts": "x\n"})
	s.git("push", "-qu", "origin", "feature/x")
	s.gitIn(s.mate, "fetch", "-q")
	s.gitIn(s.mate, "switch", "-q", "feature/x")
	s.mateCommits("their fix on x", map[string]string{"fix.ts": "fix\n"})
	s.gitIn(s.mate, "push", "-q")
	s.gitIn(s.mate, "switch", "-q", "main")
	s.mateCommits("main moves", map[string]string{"app.ts": "export const a = 2\n"})
	s.gitIn(s.mate, "push", "-q")
	s.git("fetch", "-q")
	s.git("rebase", "-q", "origin/main")
	tm := s.open("app.ts", harness.Launch{Cols: 140})
	waitStatus(tm, "feature/x")
	runPalette(tm, "Git: Sync")
	waitGit(t, "merged and pushed", func() bool {
		return strings.Contains(s.gitIn(s.root, "--git-dir", s.remote, "log", "-1", "--format=%s", "feature/x"), "Merge changes from")
	}, tm)
	if tm.Screen().Contains("Replace the Server Copy") {
		t.Fatal("offered to replace a teammate's commit")
	}
	if !strings.Contains(s.gitIn(s.root, "--git-dir", s.remote, "log", "--format=%s", "feature/x"), "their fix on x") {
		t.Fatal("teammate's commit lost")
	}
}

func TestUJCommitFromThePaletteListsFilesBeforeTheMessage(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n", "b.txt": "b\n"})
	s.write("a.md", "a2\n")
	s.write("b.txt", "b2\n")
	tm := s.open("a.md", harness.Launch{Cols: 80, Rows: 24})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Commit…")
	sc := tm.WaitFor("Nothing Staged")
	if sc.Contains("Summary of the change") {
		t.Fatalf("asked for a message before saying what gets committed:\n%s", sc.Text())
	}
	pressButton(tm, "Commit All…", "Nothing Staged")
	sc = tm.WaitFor("Commit All: 2 files")
	tm.Type("Both files")
	tm.Press("enter")
	waitGit(t, "both committed", func() bool {
		return s.git("status", "--porcelain") == "" && strings.Contains(s.git("log", "-1", "--format=%s"), "Both files")
	}, tm)
	s.write("a.md", "a3\n")
	s.git("add", "a.md")
	s.write("b.txt", "b3\n")
	runPalette(tm, "Git: Commit…")
	tm.WaitFor("Commit a.md")
	tm.Type("Only a")
	tm.Press("enter")
	waitGit(t, "only the staged file", func() bool { return strings.TrimSpace(s.git("status", "--porcelain")) == "M b.txt" }, tm)
}

func TestUJSourceControlButtonsWorkFromTheKeyboardIncludingSync(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Noor", map[string]string{"a.md": "a\n"})
	s.mateCommits("theirs", map[string]string{"b.md": "b\n"})
	s.gitIn(s.mate, "push", "-q")
	s.write("a.md", "a edited\n")
	tm := s.open("a.md", harness.Launch{Cols: 100, Rows: 24})
	waitStatus(tm, "main")
	tm.Press("ctrl+alt+g")
	sc := tm.WaitFor("Message (enter to commit)")
	if !sc.Contains("Sync") {
		t.Fatalf("no Sync button:\n%s", sc.Text())
	}
	tm.Press("tab")
	tm.WaitFor("Enter press")
	for range 3 {
		tm.Press("right")
	}
	tm.Press("enter")
	waitGit(t, "synced from the keyboard", func() bool {
		_, err := os.Stat(filepath.Join(s.dir, "b.md"))
		return err == nil
	}, tm)
	if s.read("a.md") != "a edited\n" {
		t.Fatalf("edit lost: %q", s.read("a.md"))
	}
}

func TestUJStashAndApplyStashFromThePalette(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"src/main.rs": "fn main() {}\n"})
	s.write("src/main.rs", "fn main() { wip(); }\n")
	s.write("notes.txt", "scratch\n")
	tm := s.open("src/main.rs", harness.Launch{Cols: 140, Rows: 60})
	waitStatus(tm, "main")
	waitStatus(tm, "main ●2")
	if rows := paletteRows(t, tm, "stash"); len(rows) < 2 || rows[0] != "Git: Stash Changes…" || rows[1] != "Git: Apply Stash…" {
		t.Fatalf("the palette does not list the stash commands in a code project: %q", rows)
	}
	openGitSubmenu(t, tm, "Stash")
	tm.WaitFor("Stash Changes…")
	tm.ClickText("Stash Changes…")
	tm.WaitFor("what you were doing")
	tm.Type("half-done parser")
	tm.Press("enter")
	tm.WaitFor("Stashed 2 changed files as “half-done parser”")
	waitGit(t, "a clean tree", func() bool { return s.git("status", "--porcelain") == "" }, tm)
	tm.WaitFor("fn main() {}")
	runPalette(tm, "Git: Apply Stash…")
	tm.WaitFor("Choose the stashed changes")
	tm.Press("enter")
	waitGit(t, "the edits back", func() bool {
		notes, _ := os.ReadFile(filepath.Join(s.dir, "notes.txt"))
		return string(notes) == "scratch\n" && s.read("src/main.rs") == "fn main() { wip(); }\n" && strings.TrimSpace(s.git("stash", "list")) == ""
	}, tm)
}

func TestUJApplyStashThatConflictsOpensTheLens(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"todo.md": "# Todo\n\n- one\n"})
	s.write("todo.md", "# Todo\n\n- one, stashed\n")
	s.git("stash", "push", "-q", "-m", "my list")
	s.write("todo.md", "# Todo\n\n- one, committed\n")
	s.git("commit", "-qam", "commit")
	tm := s.open("todo.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Apply Stash…")
	tm.WaitFor("Choose the stashed changes")
	tm.Press("enter")
	tm.WaitFor("The stash and your files overlap in todo.md")
	tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	tm.Press("u")
	tm.WaitGone("<<<<<<<")
	tm.Press("ctrl+s")
	waitGit(t, "stash side kept, resolved, not committed", func() bool {
		return s.read("todo.md") == "# Todo\n\n- one, stashed\n" && strings.TrimSpace(s.git("status", "--porcelain")) == "M todo.md"
	}, tm)
}

func TestUJChangesSinceListsTheRepositoryChangesSinceADate(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"old.md": "old\n"})
	s.env = append(s.env, "GIT_AUTHOR_DATE=2026-12-01T10:00:00Z", "GIT_COMMITTER_DATE=2026-12-01T10:00:00Z")
	s.write("spec.md", "spec\n")
	s.git("add", "-A")
	s.git("commit", "-qm", "spec")
	s.write("old.md", "old, edited now\n")
	tm := s.open("old.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Changes Since…")
	tm.WaitFor("This week")
	tm.Type("a date")
	tm.Press("enter")
	tm.WaitFor("Changes Since a Date")
	tm.Type("2026-11-15")
	tm.Press("enter")
	sc := tm.WaitFor("Compare: Sun 15 Nov")
	for _, want := range []string{"spec.md", "old.md"} {
		if !sc.Contains(want) {
			t.Fatalf("%s not listed:\n%s", want, sc.Text())
		}
	}
}

func TestUJRepositoryHistoryOpensTheCommitInTheDiffView(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"guide.md": "# Guide\n\nfirst\n"})
	s.write("guide.md", "# Guide\n\nsecond\n")
	s.git("commit", "-qam", "Reword the guide")
	tm := s.open("guide.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Repository History…")
	tm.WaitFor("Reword the guide")
	tm.Press("enter")
	sc := tm.WaitForFunc("the shared diff view", func(sc *rig.Screen) bool {
		return sc.Contains("first") && sc.Contains("second") && sc.Contains("Reword the guide")
	})
	if sc.Contains("diff --git") || sc.Contains("Author:") {
		t.Fatalf("raw git show:\n%s", sc.Text())
	}
}

func TestUJExportsInARepositoryStayOutOfGitLocally(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"report.md": "# Report\n\nbody\n"})
	tm := s.open("report.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	s.write("exports/report.html", "<p>body</p>\n")
	waitGit(t, "exports excluded locally", func() bool {
		data, _ := os.ReadFile(filepath.Join(s.dir, ".git", "info", "exclude"))
		return strings.Contains(string(data), "/exports/") && s.git("status", "--porcelain") == ""
	}, tm)
	if _, err := os.Stat(filepath.Join(s.dir, ".gitignore")); err == nil {
		t.Fatal("wrote a .gitignore into people's repository")
	}
}

func TestUJGitMenuFitsAn80By24Terminal(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"go.mod": "module example.com/tool\n", "main.go": "package main\n", "notes.md": "# Notes\n"})
	tm := s.open("notes.md", harness.Launch{Cols: 80, Rows: 24})
	waitStatus(tm, "main")
	harness.ClickMenu(t, tm, "Git")
	sc := tm.WaitFor("Commit…")
	_, rows := sc.Size()
	bottom := -1
	for y := 1; y < rows; y++ {
		if strings.Contains(sc.Line(y), "╰") {
			bottom = y
			break
		}
	}
	if bottom < 0 || bottom >= rows-1 || sc.Contains("▲") || sc.Contains("▼") {
		t.Fatalf("the Git menu does not fit 24 rows (bottom %d):\n%s", bottom, sc.Text())
	}
	for _, group := range []string{"Changes", "Branches", "History", "Stash", "Sync", "Pull", "Push"} {
		if !sc.Contains(group) {
			t.Errorf("Git menu lacks %q:\n%s", group, sc.Text())
		}
	}
}
