package studio

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

const qaSweepGitBefore = "# Ledger\n\nalpha line\nbeta line\ngamma line\ndelta line\nepsilon line\n"

const qaSweepGitAfter = "# Ledger\n\nalpha line\nbeta line changed\nfresh line\ngamma line\nepsilon line\n"

func qaSweepGitVault(t *testing.T) (string, []string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "vault")
	global := filepath.Join(root, "gitconfig")
	harness.WriteFile(t, global, "[user]\n\tname = Sweep\n\temail = sweep@example.com\n[init]\n\tdefaultBranch = main\n[commit]\n\tgpgsign = false\n")
	env := []string{"GIT_CONFIG_GLOBAL=" + global, "GIT_CONFIG_NOSYSTEM=1", "GIT_CEILING_DIRECTORIES=" + root}
	harness.WriteFile(t, filepath.Join(dir, "Ledger.md"), qaSweepGitBefore)
	harness.WriteFile(t, filepath.Join(dir, "Gone.md"), "soon gone\n")
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + root, "LC_ALL=C"}, env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("add", "-A")
	git("commit", "-qm", "start")
	harness.WriteFile(t, filepath.Join(dir, "Ledger.md"), qaSweepGitAfter)
	harness.WriteFile(t, filepath.Join(dir, "Untracked.md"), "new\n")
	if err := os.Remove(filepath.Join(dir, "Gone.md")); err != nil {
		t.Fatal(err)
	}
	return dir, env
}

func (r *qaSweepRun) gitTour(dir string, env []string) {
	tm := harness.Start(r.t, harness.Launch{Cmd: studioBinary, Dir: dir, Args: []string{".", "Ledger.md"}, Config: qaSweepConfig(r.th.ID), Env: env})
	r.tm = tm
	tm.WaitFor("beta line changed")
	tm.WaitForFunc("git gutter marks", func(s *rig.Screen) bool {
		x, y, ok := s.Find("fresh line")
		if !ok {
			return false
		}
		for gx := 0; gx < x; gx++ {
			if strings.TrimSpace(s.Cell(gx, y).Content) != "" && s.Cell(gx, y).Content != "5" {
				return true
			}
		}
		return false
	})
	tm.WaitStable(250 * time.Millisecond)
	r.shot("git-gutter", nil)
	runFromPalette(tm, "Git: Show Source Control")
	tm.WaitFor("Untracked.md")
	tm.WaitFor("Gone.md")
	tm.WaitStable(250 * time.Millisecond)
	r.shot("git-panel", nil)
}

func TestQASweepGitColoursAreLegibleAtEveryDepth(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	rig.Build(t, studioBinary)
	profiles := append([]struct {
		name  string
		env   []string
		depth draw.Depth
	}{{"truecolour", []string{"COLORTERM=truecolor"}, draw.DepthTrue}}, qaSweepProfiles...)
	for _, profile := range profiles {
		for _, id := range qaSweepThemeIDs() {
			t.Run(profile.name+"/"+id, func(t *testing.T) {
				t.Parallel()
				th := builtinTheme(id)
				dir, env := qaSweepGitVault(t)
				run := &qaSweepRun{t: t, th: th, audit: qaSweepNewAudit(th), depth: profile.depth, colour: profile.name == "truecolour"}
				run.gitTour(dir, append(env, profile.env...))
				if !run.colour {
					run.audit.forgive(t, profile.name)
				}
				if table := run.audit.table(); table != "" {
					t.Errorf("git colour defects with %s (theme, surface, kind, x,y, text, fg, bg, ratio, cells):\n%s", profile.name, table)
				}
			})
		}
	}
	for _, role := range []theme.Role{theme.GitAdded, theme.GitModified, theme.GitDeleted, theme.GitUntracked, theme.GitConflict, theme.GitIgnored} {
		for _, th := range theme.Builtins() {
			if !th.Style(role).FG.IsSet() {
				t.Errorf("%s has no %s colour", th.ID, role)
			}
		}
	}
}
