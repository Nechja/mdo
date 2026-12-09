package daily_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func todayName() string { return time.Now().Format("2006-01-02") }

func TestQA3DailyNoteIsOneKeyAwayAndOpensTheSameNoteAgain(t *testing.T) {
	t.Parallel()
	for _, kb := range []rig.Keyboard{rig.KeyboardLegacy, rig.KeyboardKitty} {
		dir := realVault(t)
		yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
		harness.WriteFile(t, filepath.Join(dir, "journal", yesterday+".md"), "# "+yesterday+"\n\n- [ ] carry over\n")
		tm := start(t, harness.Launch{Dir: dir, Keyboard: kb})
		tm.WaitFor("README.md")
		today := todayName()
		tm.Press("alt+shift+d")
		tm.WaitFor("# " + today)
		waitStatus(tm, "Created journal/"+today+".md")
		waitStatus(tm, "Ln 3, Col 1")
		tm.Type("- [ ] email Bob\nwrite report\n")
		tm.WaitFor("- [ ] write report")
		tm.Press("up", "up", "alt+q")
		tm.WaitFor("- [x] email Bob")
		tm.Press("ctrl+end")
		tm.Type("See [[garden note 1")
		tm.WaitFor("garden/garden note 10")
		tm.Press("enter")
		tm.WaitFor("See [[garden note 1")
		tm.Press("ctrl+s")
		file := filepath.Join(dir, "journal", today+".md")
		tm.WaitForFunc("the daily note is saved", func(*rig.Screen) bool {
			data := harness.ReadFile(t, file)
			return strings.HasPrefix(data, "# "+today+"\n\n- [x] email Bob\n- [ ] write report\n") && strings.Contains(data, "See [[garden note 1")
		})
		tm.Press("ctrl+w")
		tm.WaitGone("- [x] email Bob")
		tm.Press("alt+shift+d")
		tm.WaitFor("- [x] email Bob")
		if s := tm.Screen(); strings.Count(s.Line(1), today) != 1 {
			t.Fatalf("today's note opened twice or not at all:\n%s", s.Text())
		}
		palette(tm, "Previous Daily Note")
		tm.WaitFor("carry over")
		palette(tm, "Next Daily Note")
		tm.WaitFor("- [x] email Bob")
		harness.Quit(t, tm)
	}
}

func TestQA3EverydayWordsAreNotSpellingMistakes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "standup.md"), "# Standup\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"standup.md"}})
	tm.WaitFor("# Standup")
	tm.Press("ctrl+end")
	tm.Type("ok so the todo for the repo: fix config, update roadmap, onboarding doc asap. fyi btw the backend url changed.\n")
	tm.WaitFor("url changed.")
	waitStatus(tm, "Spelling: OK")
	tm.Type("I recieve teh email.")
	waitStatus(tm, "Spelling: 2")
}
