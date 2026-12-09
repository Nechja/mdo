package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestStatusBarShowsBranchAndDirtyCountAndOpensSourceControl(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"notes.md": "# Notes\n\nalpha\n", "todo.md": "- one\n"})
	s.write("todo.md", "- one\n- two\n")
	s.write("new idea.md", "fresh\n")
	tm := s.open("notes.md", harness.Launch{})
	sc := waitStatus(tm, "main ●2")
	x, y, _ := sc.Find("main ●2")
	tm.Click(x+1, y)
	tm.WaitFor("Changes")
	sc = tm.WaitFor("Untracked")
	for _, want := range []string{"todo.md", "new idea.md", "Commit", "Amend"} {
		if !sc.Contains(want) {
			t.Fatalf("%q missing from Source Control:\n%s", want, sc.Text())
		}
	}
	s.write("notes.md", "# Notes\n\nalpha\nchanged outside\n")
	waitStatus(tm, "main ●3")
}

func TestStatusFollowsCommitsMadeInATerminal(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	s.write("a.md", "b\n")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main ●1")
	s.git("commit", "-qam", "outside")
	tm.WaitForFunc("dirty count to clear", func(sc *rig.Screen) bool {
		line := statusLine(sc)
		return strings.Contains(line, "main") && !strings.Contains(line, "●")
	})
	s.git("switch", "-qc", "topic")
	waitStatus(tm, "topic")
}

func TestPlainFolderShowsNoGitChrome(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("a.md", "# A\n")
	tm := s.open("a.md", harness.Launch{})
	tm.WaitFor("# A")
	sc := tm.WaitStable(300e6)
	if strings.Contains(sc.Line(0), "Git") || sc.Contains("Source Control") || strings.Contains(statusLine(sc), "git") {
		t.Fatalf("git chrome outside a repository:\n%s", sc.Text())
	}
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Git: Commit")
	tm.WaitFor("⌕ Git: Commit")
	tm.ExpectNoText("Git: Commit…")
	tm.Press("esc")
	tm.WaitGone("Type a command")
}

func TestMissingGitHidesFeaturesWithOneNote(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "# A\n"})
	empty := t.TempDir()
	tm := s.open("a.md", harness.Launch{Env: []string{"PATH=" + empty}})
	sc := tm.WaitFor("Git features are off")
	if strings.Contains(sc.Line(0), "Git") || strings.Contains(statusLine(sc), "main") {
		t.Fatalf("git chrome without git:\n%s", sc.Text())
	}
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Git: Push")
	sc = tm.WaitStable(300e6)
	if n := len(sc.FindAll("Git: Push")); n != 1 {
		t.Fatalf("the palette offers Git: Push without git:\n%s", sc.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Type a command")
}

func TestBareRepositoryIsShownNotBroken(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	bare := filepath.Join(s.root, "bare.git")
	s.gitIn(s.root, "clone", "-q", "--bare", s.dir, bare)
	harness.WriteFile(t, filepath.Join(bare, "notes.md"), "# loose\n")
	tm := s.start(harness.Launch{Dir: bare, Args: []string{".", "notes.md"}})
	waitStatus(tm, "git: bare")
	runPalette(tm, "Git: Stage All Changes")
	tm.WaitFor("bare repository")
	if _, err := os.Stat(filepath.Join(bare, "index")); err == nil {
		t.Fatal("bare repository gained an index")
	}
}

func TestSubmoduleIsListedButNotEntered(t *testing.T) {
	t.Parallel()
	lib := newRepo(t, map[string]string{"lib.md": "lib\n"})
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	s.git("-c", "protocol.file.allow=always", "submodule", "add", "-q", lib.dir, "vendor/lib")
	s.git("commit", "-qm", "add lib")
	lib.write("lib.md", "lib changed\n")
	s.gitIn(filepath.Join(s.dir, "vendor", "lib"), "-c", "protocol.file.allow=always", "pull", "-q")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Show Source Control")
	sc := tm.WaitFor("Source Control")
	if sc.Contains("lib.md") {
		t.Fatalf("submodule contents listed:\n%s", sc.Text())
	}
}
