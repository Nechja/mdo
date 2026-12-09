package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	studioBinary           = "./cmd/mdo"
	wideEnoughForThemeName = 150
	fileWaitLimit          = 5 * time.Second
	fileWaitStep           = 10 * time.Millisecond
)

func start(t testing.TB, l harness.Launch) *rig.Term {
	t.Helper()
	l.Cmd = studioBinary
	return harness.Start(t, l)
}

func vaultWith(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := harness.SampleVault(t)
	for name, content := range files {
		harness.WriteFile(t, filepath.Join(dir, name), content)
	}
	return dir
}

func rigColor(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func builtinTheme(id string) *theme.Theme { return theme.NewRegistry().GetOrDefault(id) }

func find(t testing.TB, s *rig.Screen, text string) (x, y int) {
	t.Helper()
	x, y, ok := s.Find(text)
	if !ok {
		t.Fatalf("%q is not on the screen:\n%s", text, s.Text())
	}
	return x, y
}

func runFromPalette(tm *rig.Term, title string) {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(title)
	tm.WaitFor(title)
	tm.Press("enter")
	tm.WaitGone("─ Command Palette ─")
}

func clickMenu(t testing.TB, tm *rig.Term, title string) {
	t.Helper()
	line := tm.Screen().Line(0)
	x := strings.Index(line, " "+title+" ")
	if x < 0 {
		t.Fatalf("menu %q is not in the menu bar %q", title, line)
	}
	tm.Click(len([]rune(line[:x]))+2, 0)
}

func configFile(t testing.TB, tm *rig.Term) string {
	t.Helper()
	return harness.ReadFile(t, filepath.Join(tm.ConfigDir(), "config.toml"))
}

func waitFile(tm *rig.Term, path, want string) {
	holds := func() bool {
		data, err := os.ReadFile(path)
		return err == nil && strings.Contains(string(data), want)
	}
	deadline := time.NewTimer(fileWaitLimit)
	defer deadline.Stop()
	poll := time.NewTicker(fileWaitStep)
	defer poll.Stop()
	for !holds() {
		select {
		case <-poll.C:
		case <-deadline.C:
			tm.WaitForFunc("file "+filepath.Base(path)+" to contain "+want, func(*rig.Screen) bool { return holds() })
			return
		}
	}
}
