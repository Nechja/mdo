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

const sharedRepository = ".mdo will be added to this shared repository"

func teamNotesRepo(t *testing.T) *sandbox {
	t.Helper()
	s := newRepo(t, map[string]string{
		"Home.md":              "# Home\n",
		"Diary/2026-11-01.md":  "# a\n",
		"Diary/2026-11-02.md":  "# b\n",
		"Diary/2026-11-03.md":  "# c\n",
		"Templates/Meeting.md": "# Meeting\n",
	})
	s.write("Home.md", "# Home\n\nTeam notes.\n")
	s.git("-c", "user.name=Ben Writer", "-c", "user.email=ben@example.com", "commit", "-qam", "Say what this is")
	return s
}

func noMdo(t *testing.T, s *sandbox, when string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(s.dir, ".mdo")); err == nil {
		t.Fatalf("%s wrote .mdo into a shared repository", when)
	}
}

func TestUJSharedRepoDailyOfferKeepsTheChoiceInUserSettings(t *testing.T) {
	t.Parallel()
	s := teamNotesRepo(t)
	home := t.TempDir()
	tm := s.open("Home.md", harness.Launch{Home: home, Cols: 140})
	tm.WaitFor("Team notes.")
	tm.Press("alt+shift+d")
	tm.WaitFor("Use Diary/ (3 notes, YYYY-MM-DD)")
	tm.Press("enter")
	tm.WaitFor(time.Now().Format("2006-01-02") + ".md ×")
	config := filepath.Join(home, ".config", "mdo", "config.toml")
	tm.WaitForFunc("the choice in user settings", func(*rig.Screen) bool {
		data, _ := os.ReadFile(config)
		return strings.Contains(string(data), `folder = "Diary"`)
	})
	noMdo(t, s, "the daily offer")
	harness.Quit(t, tm)
}

func TestUJSharedRepoSetUpSaysMdoJoinsTheRepository(t *testing.T) {
	t.Parallel()
	s := teamNotesRepo(t)
	tm := s.start(harness.Launch{Cols: 140, Rows: 44})
	tm.WaitFor("Set Up This Folder…")
	tm.ClickText("Set Up This Folder…")
	tm.WaitFor(sharedRepository)
	tm.Press("esc")
	tm.WaitGone(sharedRepository)
	noMdo(t, s, "a cancelled set up")
	tm.ClickText("Set Up This Folder…")
	tm.WaitFor(sharedRepository)
	tm.Press("enter")
	tm.WaitGone(sharedRepository)
	noMdo(t, s, "Enter on the shared-repository set up")
	tm.ClickText("Set Up This Folder…")
	tm.WaitFor(sharedRepository)
	tm.Press("left", "enter")
	tm.WaitForFunc(".mdo written after the confirm", func(*rig.Screen) bool {
		data, err := os.ReadFile(filepath.Join(s.dir, ".mdo"))
		return err == nil && strings.Contains(string(data), `templates_folder = "Templates"`)
	})
	harness.Quit(t, tm)
}

func TestUJSharedRepoNotesOrCodeSaysMdoJoinsTheRepository(t *testing.T) {
	t.Parallel()
	s := teamNotesRepo(t)
	tm := s.open("Home.md", harness.Launch{Cols: 140, Rows: 44})
	tm.WaitFor("Team notes.")
	tm.Press("shift+f9")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.Type("Notes or code")
	tm.Press("enter")
	tm.WaitStable(300e6)
	noMdo(t, s, "searching")
	tm.Press("enter")
	tm.WaitFor("Notes or Code")
	tm.WaitFor(sharedRepository)
	tm.Press("esc")
	tm.WaitGone(sharedRepository)
	noMdo(t, s, "a cancelled notes-or-code choice")
	tm.Press("esc")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.Press("esc")
	tm.WaitGone("Search settings, shortcuts and plugins")
	harness.Quit(t, tm)
}

func TestUJSharedRepoSetTitleAsksBeforeAddingMdo(t *testing.T) {
	t.Parallel()
	s := teamNotesRepo(t)
	home := t.TempDir()
	tm := s.open("Home.md", harness.Launch{Home: home, Cols: 140, Rows: 44})
	tm.WaitFor("Team notes.")
	setTitle := func(title string) {
		runPalette(tm, "Compile Folder…")
		tm.WaitFor("Folder to compile")
		tm.Press("enter")
		tm.WaitFor("Enter choose format")
		tm.Type("t")
		tm.WaitFor("Title page:")
		tm.Type("s")
		tm.WaitFor("Title for the title page")
		tm.Type(title)
		tm.Press("enter")
		if sc := tm.WaitFor("Only for Me"); !sc.Contains("shared repository") {
			t.Fatalf("the question does not say .mdo joins the shared repository:\n%s", sc.Text())
		}
	}
	setTitle("Field Guide One")
	tm.Press("enter")
	tm.WaitGone("Only for Me")
	noMdo(t, s, "Enter on the Set Title question")
	tm.Press("esc")
	tm.WaitGone("Enter choose format")

	setTitle("Field Guide Two")
	tm.Press("left", "enter")
	tm.WaitGone("Only for Me")
	config := filepath.Join(home, ".config", "mdo", "config.toml")
	tm.WaitForFunc("the title in user settings", func(*rig.Screen) bool {
		data, _ := os.ReadFile(config)
		return strings.Contains(string(data), "Field Guide Two")
	})
	noMdo(t, s, "Only for Me")
	tm.Press("esc")
	tm.WaitGone("Enter choose format")

	setTitle("Field Guide Three")
	tm.Press("left", "left", "enter")
	tm.WaitForFunc(".mdo written after the confirm", func(*rig.Screen) bool {
		data, err := os.ReadFile(filepath.Join(s.dir, ".mdo"))
		return err == nil && strings.Contains(string(data), "Field Guide Three")
	})
	harness.Quit(t, tm)
}
