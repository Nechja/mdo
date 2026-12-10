package daily_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJDailyOfferKeepsTheChoiceOutOfHomeAndCodeFolders(t *testing.T) {
	t.Parallel()
	for name, code := range map[string]bool{"home": false, "code repo": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			home := dir
			if code {
				home = t.TempDir()
				harness.WriteFile(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
				harness.WriteFile(t, filepath.Join(dir, "go.mod"), "module journal\n")
			}
			dailyNotesIn(t, dir, "Diary", "2026-11-01", "2026-11-02", "2026-11-03")
			tm := start(t, harness.Launch{Dir: dir, Home: home, Args: []string{"Home.md"}, Cols: 140})
			tm.WaitFor("# Home")
			tm.Press("alt+shift+d")
			tm.WaitFor("Use Diary/")
			tm.WaitFor("Keep journal/")
			tm.Press("enter")
			tm.WaitFor(time.Now().Format("2006-01-02") + ".md ×")
			config := filepath.Join(home, ".config", "mdo", "config.toml")
			tm.WaitForFunc("the choice in user settings", func(*rig.Screen) bool {
				data, _ := os.ReadFile(config)
				return strings.Contains(string(data), `folder = "Diary"`)
			})
			if _, err := os.Stat(filepath.Join(dir, ".mdo")); err == nil {
				t.Fatalf("the daily offer wrote .mdo into %s", name)
			}
			harness.Quit(t, tm)
		})
	}
}
