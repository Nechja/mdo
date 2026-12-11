package git_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const binary = "./cmd/mdo"

const darkTheme = "trans-dark"

type sandbox struct {
	t    testing.TB
	root string
	dir  string
	env  []string
}

func newSandbox(t testing.TB) *sandbox {
	t.Helper()
	root := t.TempDir()
	global := filepath.Join(root, "gitconfig")
	harness.WriteFile(t, global, "[user]\n\tname = Ada Tester\n\temail = ada@example.com\n[init]\n\tdefaultBranch = main\n[commit]\n\tgpgsign = false\n[core]\n\tautocrlf = false\n")
	s := &sandbox{t: t, root: root, dir: filepath.Join(root, "repo")}
	s.env = []string{
		"GIT_CONFIG_GLOBAL=" + global,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES=" + root,
		"GIT_AUTHOR_DATE=2026-01-02T03:04:05Z",
		"GIT_COMMITTER_DATE=2026-01-02T03:04:05Z",
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return s
}

func newRepo(t testing.TB, files map[string]string) *sandbox {
	t.Helper()
	s := newSandbox(t)
	s.git("init", "-q")
	for name, content := range files {
		s.write(name, content)
	}
	s.git("add", "-A")
	s.git("commit", "-qm", "Initial notes")
	return s
}

func newBackupRepo(t testing.TB, files map[string]string) *sandbox {
	t.Helper()
	s := newSandbox(t)
	harness.WriteFile(t, filepath.Join(s.root, "gitconfig"), "[user]\n\tname = MDO backup\n\temail = mdo@localhost\n[init]\n\tdefaultBranch = main\n[commit]\n\tgpgsign = false\n[core]\n\tautocrlf = false\n")
	s.git("init", "-q")
	for name, content := range files {
		s.write(name, content)
	}
	s.git("add", "-A")
	s.git("commit", "-qm", "Start backup")
	return s
}

func (s *sandbox) git(args ...string) string {
	s.t.Helper()
	return s.gitIn(s.dir, args...)
}

func (s *sandbox) gitIn(dir string, args ...string) string {
	s.t.Helper()
	out, err := s.run(dir, args...)
	if err != nil {
		s.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return out
}

func (s *sandbox) gitTry(args ...string) (string, error) { return s.run(s.dir, args...) }

func (s *sandbox) run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + s.root, "LC_ALL=C"}, s.env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (s *sandbox) write(name, content string) {
	s.t.Helper()
	harness.WriteFile(s.t, filepath.Join(s.dir, name), content)
}

func (s *sandbox) read(name string) string {
	s.t.Helper()
	return harness.ReadFile(s.t, filepath.Join(s.dir, name))
}

func (s *sandbox) start(l harness.Launch) *rig.Term {
	s.t.Helper()
	l.Cmd = binary
	if l.Dir == "" {
		l.Dir = s.dir
	}
	if l.Config == "" {
		l.Config = "theme = \"" + darkTheme + "\"\n[ui]\n"
	}
	l.Env = append(append([]string{}, s.env...), l.Env...)
	return harness.Start(s.t, l)
}

func (s *sandbox) open(file string, l harness.Launch) *rig.Term {
	s.t.Helper()
	l.Args = append([]string{"."}, file)
	tm := s.start(l)
	tm.WaitFor(file)
	return tm
}

var statusLine = harness.StatusLine

var waitStatus = harness.WaitStatus

func runPalette(tm *rig.Term, title string) {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(title)
	tm.WaitForFunc("palette to list "+title, func(s *rig.Screen) bool {
		return len(s.FindAll(title)) >= 2
	})
	tm.Press("enter")
	tm.WaitGone("Type a command")
}

var colorOf = harness.Color

func role(r theme.Role) rig.Color {
	return colorOf(theme.NewRegistry().GetOrDefault(darkTheme).Style(r).FG)
}

func gutterFg(s *rig.Screen, line string) (rig.Color, bool) {
	x, y, ok := s.Find(line)
	if !ok {
		return rig.Color{}, false
	}
	for gx := x - 1; gx >= 0; gx-- {
		c := s.Cell(gx, y)
		if c.Content == "▌" || c.Content == "▔" {
			return c.Fg, true
		}
	}
	return rig.Color{}, false
}

func waitGutter(tm *rig.Term, line string, want rig.Color) *rig.Screen {
	return tm.WaitForFunc("gutter mark beside "+line, func(s *rig.Screen) bool {
		got, ok := gutterFg(s, line)
		return ok && got == want
	})
}

func waitNoGutter(tm *rig.Term, line string) *rig.Screen {
	return tm.WaitForFunc("no gutter mark beside "+line, func(s *rig.Screen) bool {
		_, y, found := s.Find(line)
		_, ok := gutterFg(s, line)
		return found && !ok && y >= 0
	})
}

func waitGit(t testing.TB, what string, check func() bool, tm *rig.Term) {
	t.Helper()
	tm.WaitForFunc(what, func(*rig.Screen) bool { return check() })
}

func openGitSubmenu(t testing.TB, tm *rig.Term, title string) {
	t.Helper()
	harness.ClickMenu(t, tm, "Git")
	sc := tm.WaitFor("Commit…")
	for _, p := range sc.FindAll(title) {
		line := []rune(sc.Line(p.Y))
		end := p.X + len([]rune(title))
		before := strings.TrimRight(string(line[:p.X]), " ")
		if strings.HasSuffix(before, "│") && end < len(line) && line[end] == ' ' {
			tm.Click(p.X, p.Y)
			return
		}
	}
	t.Fatalf("no %s submenu in the Git menu:\n%s", title, sc.Text())
}
